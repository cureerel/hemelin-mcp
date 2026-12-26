package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cureerel/hemelin-mcp/internal/client"
	"github.com/cureerel/hemelin-mcp/internal/config"
)

const mcpVersion = "0.2.0"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolAnnotations struct {
	ReadOnlyHint    *bool `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool `json:"idempotentHint,omitempty"`
}

type toolDef struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	InputSchema map[string]any   `json:"inputSchema"`
	Annotations *toolAnnotations `json:"annotations,omitempty"`
}

func boolPtr(b bool) *bool { return &b }

var (
	readOnlyAnn    = &toolAnnotations{ReadOnlyHint: boolPtr(true), DestructiveHint: boolPtr(false), IdempotentHint: boolPtr(true)}
	destructiveAnn = &toolAnnotations{ReadOnlyHint: boolPtr(false), DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(false)}
	idempotentAnn  = &toolAnnotations{ReadOnlyHint: boolPtr(false), DestructiveHint: boolPtr(false), IdempotentHint: boolPtr(true)}
)

var (
	idemMu    sync.Mutex
	idemCache = map[string]string{}
)

func webBaseURL(webLoginURL string) string {
	u, err := url.Parse(strings.TrimSpace(webLoginURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

var (
	cbOnce sync.Once
	cbURL  string
	cbDone = make(chan struct{}, 4)
)

func ensureCallbackServer(cfg config.Config, cli *client.HemelinClient) string {
	cbOnce.Do(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return
		}
		cbURL = fmt.Sprintf("http://%s/callback", ln.Addr().String())
		mux := http.NewServeMux()
		mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			sts := strings.TrimSpace(r.URL.Query().Get("sts_key"))
			if sts == "" && r.Method == http.MethodPost {
				var body struct {
					STSKey string `json:"sts_key"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				sts = strings.TrimSpace(body.STSKey)
			}
			if sts == "" {
				http.Error(w, "missing sts_key", http.StatusBadRequest)
				return
			}
			if _, exErr := cli.ExchangeSTS(context.Background(), sts); exErr != nil {
				http.Error(w, "failed to verify sts_key: "+exErr.Error(), http.StatusUnauthorized)
				return
			}
			select {
			case cbDone <- struct{}{}:
			default:
			}
			if r.Method == http.MethodPost {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"success":true,"message":"STS key verified and activated"}`))
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><body style="font-family:sans-serif;text-align:center;padding:48px"><h2>Hemelin Agent Authorized</h2><p>Your STS key was received and activated. You may close this window.</p></body></html>`))
		})
		srv := &http.Server{Handler: mux}
		go func() {
			if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Printf("callback server stopped: %v", err)
			}
		}()
		_ = cfg
	})
	return cbURL
}

func objSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func numProp(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func intProp(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }
func boolProp(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }
func enumProp(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}
func arrStrProp(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

func allTools() []toolDef {
	return []toolDef{
		// Identity, Health & STS Key Management (User-only; zero admin/moderator tools)
		{Name: "mcp_web_login", Description: "Get the reusable browser login URL (WEB_LOGIN_URL + callback) so the user can sign in and authorize this MCP session.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "mcp_login", Description: "Direct login with email + password (fallback when browser is unavailable).", InputSchema: objSchema(map[string]any{
			"email": strProp("User email"), "password": strProp("User password"), "agent_name": strProp("Optional agent label"), "ttl_hours": intProp("STS key lifetime in hours (default 2, max 24)"),
		}, "email", "password")},
		{Name: "mcp_exchange_sts", Description: "Exchange an STS key (hm_sts_...) for a fresh user access token.", InputSchema: objSchema(map[string]any{"sts_key": strProp("STS key")}, "sts_key"), Annotations: idempotentAnn},
		{Name: "whoami", Description: "Return the signed-in user's profile (user_id, name, email, role).", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "get_profile", Description: "Alias for whoami: return the signed-in user's profile.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "session_info", Description: "Return STS session status, API URL, and token expiry seconds remaining.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "logout", Description: "Clear the local persisted MCP session (~/.hemelin/session.json).", InputSchema: objSchema(map[string]any{}), Annotations: destructiveAnn},
		{Name: "health", Description: "Report API reachability, auth state, and server version.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "server_info", Description: "Report hemelin-mcp version, configured endpoints, and capabilities.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "create_sts_key", Description: "Create a new STS key for the signed-in user (optionally read_only).", InputSchema: objSchema(map[string]any{"name": strProp("Agent key label"), "ttl_hours": intProp("Lifetime in hours (default 2, max 720)"), "read_only": boolProp("If true, issues a read-only STS key")})},
		{Name: "list_sts_keys", Description: "List the signed-in user's STS keys.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "revoke_sts_key", Description: "Revoke an STS key by ID.", InputSchema: objSchema(map[string]any{"id": strProp("STS key ID")}, "id"), Annotations: destructiveAnn},

		// Geocode, Media & One-Shot Compose
		{Name: "geocode", Description: "Pre-check an address + city to get latitude/longitude before uploading media.", InputSchema: objSchema(map[string]any{
			"address": strProp("Street address / locality"), "city": strProp("City"),
		}, "address", "city"), Annotations: readOnlyAnn},
		{Name: "upload_media", Description: "Upload one file, multiple file_paths[], or all images/videos in a directory. Returns storage keys, public URLs, and image dimensions.", InputSchema: objSchema(map[string]any{
			"file_path":  strProp("Single file path"),
			"file_paths": arrStrProp("Array of local file paths"),
			"directory":  strProp("Directory containing images/videos to upload"),
			"scope":      enumProp("Storage scope (default: listing)", "listing", "spot"),
		})},
		{Name: "batch_upload_media", Description: "Alias for upload_media with file_paths[] or directory; returns keys, public URLs, and image dimensions.", InputSchema: objSchema(map[string]any{
			"file_paths": arrStrProp("Array of local file paths"),
			"directory":  strProp("Directory containing images/videos to upload"),
			"scope":      enumProp("Storage scope (default: listing)", "listing", "spot"),
		})},
		{Name: "compose_listing", Description: "One-shot tool: uploads file_paths[] or directory, auto-geocodes if lat/lng omitted, creates, and publishes. Supports dry_run and idempotency_key.", InputSchema: objSchema(map[string]any{
			"name": strProp("Title"), "description": strProp("Description"),
			"property_type": enumProp("Property type", "apartment", "house", "room", "pg", "studio", "villa", "commercial", "plot"),
			"rent_amount": numProp("Rent amount"), "city": strProp("City"), "address_line1": strProp("Street address"),
			"latitude": numProp("Optional latitude (auto-geocoded if omitted)"), "longitude": numProp("Optional longitude (auto-geocoded if omitted)"),
			"file_paths": arrStrProp("Local image/video paths (first is cover)"), "directory": strProp("Optional folder of images"),
			"deposit": numProp("Optional deposit"), "bedrooms": intProp("Optional bedrooms"), "bathrooms": intProp("Optional bathrooms"),
			"dry_run": boolProp("If true, validates schema, files, and geocode without creating"),
			"idempotency_key": strProp("Optional unique key to prevent duplicate creation on retry"),
		}, "name", "description", "rent_amount", "city", "address_line1")},

		// Listings (User / Host)
		{Name: "search_listings", Description: "Search property listings with keyword, city, locality, property_type, price range, extended filters, sort, and pagination.", InputSchema: objSchema(map[string]any{
			"q": strProp("Search query"), "city": strProp("City"), "locality": strProp("Locality"), "region": strProp("State/Region"),
			"property_type": enumProp("Property type", "apartment", "house", "room", "pg", "studio", "villa", "commercial", "plot"),
			"rent_min": numProp("Minimum rent"), "rent_max": numProp("Maximum rent"),
			"bedrooms_min": intProp("Minimum bedrooms"), "furnishing": enumProp("Furnishing", "furnished", "semi_furnished", "unfurnished"),
			"available_from": strProp("YYYY-MM-DD"), "pets": boolProp("Pets allowed"),
			"sort": enumProp("Sort order", "latest", "rent_asc", "rent_desc", "distance"), "limit": intProp("Page size"), "cursor": strProp("Next page cursor"),
		}), Annotations: readOnlyAnn},
		{Name: "nearby_listings", Description: "Find property listings near lat/lng sorted by distance.", InputSchema: objSchema(map[string]any{
			"lat": numProp("Latitude"), "lng": numProp("Longitude"), "limit": intProp("Max results"),
			"property_type": enumProp("Property type", "apartment", "house", "room", "pg", "studio", "villa", "commercial", "plot"),
			"rent_max": numProp("Maximum rent"),
		}, "lat", "lng"), Annotations: readOnlyAnn},
		{Name: "list_localities", Description: "List localities/places for a city (default country: india).", InputSchema: objSchema(map[string]any{
			"city": strProp("City slug or name"), "state": strProp("State slug or name"), "country": strProp("Country (default: india)"),
		}), Annotations: readOnlyAnn},
		{Name: "get_listing", Description: "Get details for a property listing by ID.", InputSchema: objSchema(map[string]any{"id": strProp("Listing ID")}, "id"), Annotations: readOnlyAnn},
		{Name: "preview_listing", Description: "Return a concise summary (name, rent, images_count, geocode, status, web_url) for a listing.", InputSchema: objSchema(map[string]any{"id": strProp("Listing ID")}, "id"), Annotations: readOnlyAnn},
		{Name: "my_listings", Description: "List properties created by the signed-in user.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "create_listing", Description: "Create a new property listing draft (auto-geocodes lat/lng from address_line1+city if omitted). Supports idempotency_key.", InputSchema: objSchema(map[string]any{
			"name": strProp("Title"), "description": strProp("Description"),
			"property_type": enumProp("Property type", "apartment", "house", "room", "pg", "studio", "villa", "commercial", "plot"),
			"rent_amount": numProp("Rent amount"), "city": strProp("City"), "address_line1": strProp("Street address"),
			"latitude": numProp("Optional latitude"), "longitude": numProp("Optional longitude"),
			"images": arrStrProp("Storage keys from upload_media (first is cover)"),
			"idempotency_key": strProp("Optional unique key to prevent duplicate creation on retry"),
		}, "name", "description", "rent_amount", "city", "address_line1")},
		{Name: "duplicate_listing", Description: "Clone an existing listing as a new draft with optional patch overrides.", InputSchema: objSchema(map[string]any{
			"id": strProp("Source Listing ID"), "patch": map[string]any{"type": "object", "description": "Optional fields to override"},
		}, "id")},
		{Name: "update_images", Description: "Replace or reorder listing images (first key is cover).", InputSchema: objSchema(map[string]any{
			"id": strProp("Listing ID"), "images": arrStrProp("Ordered storage keys"),
		}, "id", "images"), Annotations: idempotentAnn},
		{Name: "update_listing", Description: "Update an existing property listing owned by the user.", InputSchema: objSchema(map[string]any{
			"id": strProp("Listing ID"), "patch": map[string]any{"type": "object", "description": "Fields to update"},
		}, "id", "patch"), Annotations: idempotentAnn},
		{Name: "publish_listing", Description: "Publish a draft/paused listing.", InputSchema: objSchema(map[string]any{"id": strProp("Listing ID")}, "id"), Annotations: idempotentAnn},
		{Name: "pause_listing", Description: "Pause an active listing.", InputSchema: objSchema(map[string]any{"id": strProp("Listing ID")}, "id"), Annotations: idempotentAnn},
		{Name: "delete_listing", Description: "Delete a listing owned by the user.", InputSchema: objSchema(map[string]any{"id": strProp("Listing ID")}, "id"), Annotations: destructiveAnn},

		// Tourist Spots (User)
		{Name: "search_spots", Description: "Search tourist spots by keyword, category, and coordinates.", InputSchema: objSchema(map[string]any{
			"q": strProp("Search keyword"), "category": strProp("Spot category"), "lat": numProp("Latitude"), "lng": numProp("Longitude"), "radius_km": numProp("Radius in km"),
		})},
		{Name: "nearby_spots", Description: "Find nearby tourist spots around lat/lng.", InputSchema: objSchema(map[string]any{
			"lat": numProp("Latitude"), "lng": numProp("Longitude"), "radius_km": numProp("Radius in km"), "q": strProp("Search query"), "category": strProp("Category"),
		})},
		{Name: "get_spot", Description: "Get tourist spot details by ID.", InputSchema: objSchema(map[string]any{"id": strProp("Spot ID")}, "id")},
		{Name: "my_spots", Description: "List tourist spots created by the signed-in user.", InputSchema: objSchema(map[string]any{})},
		{Name: "create_spot", Description: "Create a community tourist spot (does not change user role).", InputSchema: objSchema(map[string]any{
			"name": strProp("Spot name"), "category": strProp("Spot category"), "description": strProp("Description"),
			"city": strProp("City"), "latitude": numProp("Latitude"), "longitude": numProp("Longitude"),
		}, "name", "category", "latitude", "longitude")},
		{Name: "update_spot", Description: "Update a tourist spot created by the user.", InputSchema: objSchema(map[string]any{
			"id": strProp("Spot ID"), "patch": map[string]any{"type": "object", "description": "Fields to update"},
		}, "id", "patch")},
		{Name: "submit_spot", Description: "Submit a draft tourist spot for verification.", InputSchema: objSchema(map[string]any{"id": strProp("Spot ID")}, "id")},
		{Name: "report_spot", Description: "Report a tourist spot with a reason.", InputSchema: objSchema(map[string]any{
			"id": strProp("Spot ID"), "reason": strProp("Reason"), "details": strProp("Details"),
		}, "id", "reason")},

		// Bookings (unified string IDs, numeric money)
		{Name: "get_availability", Description: "Check if a listing is available or already booked.", InputSchema: objSchema(map[string]any{"listing_id": strProp("Listing ID")}, "listing_id"), Annotations: readOnlyAnn},
		{Name: "create_booking", Description: "Request a booking for a listing (use ask -> match -> confirm flow). Supports idempotency_key.", InputSchema: objSchema(map[string]any{
			"listing_id": strProp("Listing ID"), "rent_amount": numProp("Rent amount"), "deposit": numProp("Deposit"), "start_date": strProp("YYYY-MM-DD"),
			"idempotency_key": strProp("Optional unique key to prevent duplicate booking on retry"),
		}, "listing_id", "rent_amount", "deposit", "start_date")},
		{Name: "compose_booking", Description: "Submit a confirmed booking with optional special_instructions and idempotency_key.", InputSchema: objSchema(map[string]any{
			"listing_id": strProp("Listing ID"), "rent_amount": numProp("Rent amount"), "deposit": numProp("Deposit"), "start_date": strProp("YYYY-MM-DD"),
			"special_instructions": strProp("Optional note"), "idempotency_key": strProp("Optional unique key"),
		}, "listing_id", "rent_amount", "deposit", "start_date")},
		{Name: "my_bookings", Description: "List bookings for the signed-in user (as tenant or host).", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "list_bookings_by_range", Description: "List user bookings overlapping start_date..end_date (YYYY-MM-DD).", InputSchema: objSchema(map[string]any{
			"start_date": strProp("YYYY-MM-DD"), "end_date": strProp("YYYY-MM-DD"),
		}, "start_date", "end_date"), Annotations: readOnlyAnn},
		{Name: "get_booking", Description: "Get booking details by ID.", InputSchema: objSchema(map[string]any{"id": strProp("Booking ID")}, "id"), Annotations: readOnlyAnn},
		{Name: "update_booking_status", Description: "Update booking status: accepted | rejected | completed | cancelled.", InputSchema: objSchema(map[string]any{
			"id": strProp("Booking ID"), "status": enumProp("New status", "accepted", "rejected", "completed", "cancelled"), "reason": strProp("Optional reason for rejection"),
		}, "id", "status")},
		{Name: "accept_booking", Description: "Accept a pending booking (host).", InputSchema: objSchema(map[string]any{"id": strProp("Booking ID")}, "id")},
		{Name: "reject_booking", Description: "Reject a pending booking (host).", InputSchema: objSchema(map[string]any{"id": strProp("Booking ID"), "reason": strProp("Reason")}, "id", "reason")},
		{Name: "complete_booking", Description: "Mark a booking completed.", InputSchema: objSchema(map[string]any{"id": strProp("Booking ID")}, "id")},
		{Name: "cancel_booking", Description: "Cancel a booking.", InputSchema: objSchema(map[string]any{"id": strProp("Booking ID")}, "id"), Annotations: destructiveAnn},

		// Chat & Notifications
		{Name: "unread_count", Description: "Get unread notification and conversation counts cheaply.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "list_conversations", Description: "List the user's chat conversations.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "list_messages", Description: "List messages in a conversation.", InputSchema: objSchema(map[string]any{"conversation_id": strProp("Conversation ID")}, "conversation_id"), Annotations: readOnlyAnn},
		{Name: "search_messages", Description: "Search messages in a conversation by keyword.", InputSchema: objSchema(map[string]any{"conversation_id": strProp("Conversation ID"), "q": strProp("Keyword")}, "conversation_id", "q"), Annotations: readOnlyAnn},
		{Name: "send_message", Description: "Send a chat message in a conversation.", InputSchema: objSchema(map[string]any{"conversation_id": strProp("Conversation ID"), "body": strProp("Message text")}, "conversation_id", "body")},
		{Name: "create_direct_chat", Description: "Start or open a direct chat with another user.", InputSchema: objSchema(map[string]any{"other_user_id": strProp("Target user ID")}, "other_user_id")},
		{Name: "list_notifications", Description: "List the user's notifications.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "mark_notification_read", Description: "Mark a notification as read.", InputSchema: objSchema(map[string]any{"id": strProp("Notification ID")}, "id"), Annotations: idempotentAnn},

		// Ratings, Places & Batch
		{Name: "get_rating_config", Description: "Get dynamic rating criteria for listing, host, user, or spot.", InputSchema: objSchema(map[string]any{"target_type": enumProp("Target type", "listing", "host", "user", "spot")}, "target_type"), Annotations: readOnlyAnn},
		{Name: "get_rating_summary", Description: "Get rating average and breakdown for a target.", InputSchema: objSchema(map[string]any{"target_type": enumProp("Target type", "listing", "host", "user", "spot"), "target_id": strProp("Target ID")}, "target_type", "target_id"), Annotations: readOnlyAnn},
		{Name: "list_reviews", Description: "List reviews for a target.", InputSchema: objSchema(map[string]any{"target_type": enumProp("Target type", "listing", "host", "user", "spot"), "target_id": strProp("Target ID")}, "target_type", "target_id"), Annotations: readOnlyAnn},
		{Name: "submit_review", Description: "Submit a rating & review for a listing, host, user, or spot.", InputSchema: objSchema(map[string]any{
			"target_type": enumProp("Target type", "listing", "host", "user", "spot"), "target_id": strProp("Target ID"), "overall_rating": numProp("1-5"), "comment": strProp("Comment"),
			"criteria": map[string]any{"type": "array", "description": "Array of {key, rating}"},
		}, "target_type", "target_id", "overall_rating")},
		{Name: "rate_listing", Description: "Submit a 1-5 rating and optional comment for a listing.", InputSchema: objSchema(map[string]any{
			"listing_id": strProp("Listing ID"), "rating": numProp("1-5"), "comment": strProp("Optional comment"),
		}, "listing_id", "rating")},
		{Name: "places_overview", Description: "Get countries, cities, and property types overview.", InputSchema: objSchema(map[string]any{}), Annotations: readOnlyAnn},
		{Name: "batch", Description: "Execute up to 10 read/write tool calls in one RPC round-trip.", InputSchema: objSchema(map[string]any{
			"calls": map[string]any{"type": "array", "description": "Array of {name, arguments}"},
		}, "calls")},
	}
}

func collectMediaPaths(args map[string]any) ([]string, error) {
	var paths []string
	if fp, ok := args["file_path"].(string); ok && strings.TrimSpace(fp) != "" {
		paths = append(paths, strings.TrimSpace(fp))
	}
	if rawArr, ok := args["file_paths"].([]any); ok {
		for _, item := range rawArr {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				paths = append(paths, strings.TrimSpace(s))
			}
		}
	}
	if dir, ok := args["directory"].(string); ok && strings.TrimSpace(dir) != "" {
		entries, err := os.ReadDir(strings.TrimSpace(dir))
		if err != nil {
			return nil, fmt.Errorf("read directory failed: %w", err)
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			switch ext {
			case ".jpg", ".jpeg", ".png", ".webp", ".mp4", ".mov":
				paths = append(paths, filepath.Join(strings.TrimSpace(dir), e.Name()))
			}
		}
		sort.Strings(paths)
	}
	return paths, nil
}

func uploadBatch(ctx context.Context, cli *client.HemelinClient, tok, scope string, paths []string) ([]map[string]any, []string, error) {
	var items []map[string]any
	var keys []string
	for _, fp := range paths {
		if len(keys) >= 30 {
			break
		}
		data, err := os.ReadFile(fp)
		if err != nil {
			return nil, nil, fmt.Errorf("read file %s failed: %w", fp, err)
		}
		ext := strings.ToLower(filepath.Ext(fp))
		if ext == "" {
			ext = ".jpg"
		}
		ct := mime.TypeByExtension(ext)
		if ct == "" {
			ct = "image/jpeg"
		}
		rb := make([]byte, 8)
		_, _ = rand.Read(rb)
		storagePath := "listings/" + hex.EncodeToString(rb) + ext
		if scope == "spot" {
			storagePath = "spots/mcp/" + hex.EncodeToString(rb) + ext
		}
		key, pubURL, err := cli.UploadFile(ctx, tok, storagePath, ct, data)
		if err != nil {
			return nil, nil, err
		}
		keys = append(keys, key)
		item := map[string]any{"file": fp, "key": key, "url": pubURL, "content_type": ct, "size": len(data)}
		if cfg, _, derr := image.DecodeConfig(bytes.NewReader(data)); derr == nil {
			item["width"] = cfg.Width
			item["height"] = cfg.Height
		}
		items = append(items, item)
	}
	return items, keys, nil
}

func jsonErr(errType, message string, extra map[string]any) error {
	payload := map[string]any{"error": errType, "message": message}
	for k, v := range extra {
		payload[k] = v
	}
	b, _ := json.Marshal(payload)
	return fmt.Errorf("%s", string(b))
}

func callTool(ctx context.Context, cfg config.Config, cli *client.HemelinClient, name string, args map[string]any, overrideSTS string) (string, error) {
	str := func(k string) string { v, _ := args[k].(string); return v }
	idStr := func(k string) string { return fmt.Sprintf("%v", args[k]) }

	switch name {
	case "mcp_web_login":
		cb := ensureCallbackServer(cfg, cli)
		loginURL := cfg.WebLoginURL
		if cb != "" {
			loginURL = cfg.WebLoginURL + "?callback=" + url.QueryEscape(cb)
		}
		b, _ := json.Marshal(map[string]any{
			"web_login_url": loginURL,
			"callback_url":  cb,
			"instructions":  "Do NOT try to open a browser yourself. Give web_login_url to the user as a clickable link. When the user opens it (logging in first if needed) and clicks Authorize, the page POSTs the STS key to callback_url and activates this session automatically.",
		})
		return string(b), nil
	case "mcp_login":
		raw, err := cli.Do(ctx, "POST", "/auth/mcp/login", args, "")
		if err != nil {
			return "", jsonErr("login_failed", err.Error(), nil)
		}
		var env struct {
			Data struct {
				STSKey      string `json:"sts_key"`
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &env) == nil {
			cli.SetSession(env.Data.STSKey, env.Data.AccessToken)
		}
		return string(raw), nil
	case "mcp_exchange_sts":
		res, err := cli.ExchangeSTS(ctx, str("sts_key"))
		if err != nil {
			return "", jsonErr("sts_exchange_failed", err.Error(), nil)
		}
		b, _ := json.Marshal(res)
		return string(b), nil
	case "session_info":
		_, err := cli.EnsureToken(ctx, overrideSTS, true)
		hasSTS, exp := cli.SessionInfo()
		rem := int64(0)
		if !exp.IsZero() && exp.After(time.Now().UTC()) {
			rem = int64(time.Until(exp).Seconds())
		}
		b, _ := json.Marshal(map[string]any{
			"authenticated":     err == nil,
			"has_sts_key":       hasSTS,
			"access_expires_at": exp,
			"seconds_remaining": rem,
			"api_url":           cfg.APIURL,
			"web_login_url":     cfg.WebLoginURL,
		})
		return string(b), nil
	case "logout":
		cli.ClearSession()
		return `{"ok":true,"authenticated":false}`, nil
	case "health":
		_, tokErr := cli.EnsureToken(ctx, overrideSTS, true)
		_, pingErr := cli.Do(ctx, "GET", "/search/places", nil, "")
		b, _ := json.Marshal(map[string]any{
			"ok":            pingErr == nil,
			"version":       mcpVersion,
			"api_url":       cfg.APIURL,
			"api_reachable": pingErr == nil,
			"authenticated": tokErr == nil,
		})
		return string(b), nil
	case "server_info":
		b, _ := json.Marshal(map[string]any{
			"name":          "hemelin-mcp",
			"version":       mcpVersion,
			"api_url":       cfg.APIURL,
			"web_login_url": cfg.WebLoginURL,
			"capabilities":  []string{"structuredContent", "annotations", "idempotency_key", "dry_run", "batch", "geocode"},
		})
		return string(b), nil
	case "geocode":
		lat, lng, gerr := client.GeocodeAddress(ctx, str("address"), str("city"))
		if gerr != nil {
			return "", jsonErr("geocode_failed", gerr.Error(), nil)
		}
		b, _ := json.Marshal(map[string]any{"latitude": lat, "longitude": lng, "address": str("address"), "city": str("city")})
		return string(b), nil
	case "batch":
		rawCalls, _ := args["calls"].([]any)
		if len(rawCalls) == 0 {
			return "", jsonErr("invalid_input", "calls array is required", nil)
		}
		if len(rawCalls) > 10 {
			rawCalls = rawCalls[:10]
		}
		results := make([]map[string]any, 0, len(rawCalls))
		for _, item := range rawCalls {
			callMap, _ := item.(map[string]any)
			tName, _ := callMap["name"].(string)
			tArgs, _ := callMap["arguments"].(map[string]any)
			if tArgs == nil {
				tArgs = map[string]any{}
			}
			if tName == "batch" {
				results = append(results, map[string]any{"name": tName, "error": "nested batch not allowed"})
				continue
			}
			resText, rerr := callTool(ctx, cfg, cli, tName, tArgs, overrideSTS)
			if rerr != nil {
				results = append(results, map[string]any{"name": tName, "error": rerr.Error()})
			} else {
				var parsed any
				if json.Unmarshal([]byte(resText), &parsed) == nil {
					results = append(results, map[string]any{"name": tName, "result": parsed})
				} else {
					results = append(results, map[string]any{"name": tName, "result": resText})
				}
			}
		}
		b, _ := json.Marshal(map[string]any{"results": results, "count": len(results)})
		return string(b), nil
	}

	isPublicRead := map[string]bool{
		"search_listings":    true,
		"nearby_listings":    true,
		"list_localities":    true,
		"get_listing":        true,
		"preview_listing":    true,
		"search_spots":       true,
		"nearby_spots":       true,
		"get_spot":           true,
		"get_rating_config":  true,
		"get_rating_summary": true,
		"list_reviews":       true,
		"places_overview":    true,
	}[name]

	tok, err := cli.EnsureToken(ctx, overrideSTS, !isPublicRead)
	if err != nil {
		cb := ensureCallbackServer(cfg, cli)
		loginURL := cfg.WebLoginURL
		if cb != "" {
			loginURL = cfg.WebLoginURL + "?callback=" + url.QueryEscape(cb)
		}
		return "", jsonErr("auth_required", "User must sign in first", map[string]any{"login_url": loginURL, "callback_url": cb})
	}

	var method, path string
	var body any

	switch name {
	case "whoami", "get_profile":
		uid := client.UserIDFromJWT(tok)
		if uid == "" {
			return "", jsonErr("profile_error", "could not determine user_id from token", nil)
		}
		method, path = "GET", "/user/"+uid
	case "create_sts_key":
		reqBody := map[string]any{}
		for k, v := range args {
			if k != "read_only" {
				reqBody[k] = v
			}
		}
		if ro, ok := args["read_only"].(bool); ok && ro {
			reqBody["scopes"] = []string{"read"}
		}
		method, path, body = "POST", "/auth/mcp/sts-keys", reqBody
	case "list_sts_keys":
		method, path = "GET", "/auth/mcp/sts-keys"
	case "revoke_sts_key":
		method, path = "DELETE", "/auth/mcp/sts-keys/"+idStr("id")

	case "upload_media", "batch_upload_media":
		paths, perr := collectMediaPaths(args)
		if perr != nil {
			return "", jsonErr("invalid_input", perr.Error(), nil)
		}
		if len(paths) == 0 {
			return "", jsonErr("invalid_input", "provide file_path, file_paths[], or directory", nil)
		}
		items, keys, uerr := uploadBatch(ctx, cli, tok, str("scope"), paths)
		if uerr != nil {
			return "", jsonErr("upload_failed", uerr.Error(), nil)
		}
		b, _ := json.Marshal(map[string]any{"uploaded": items, "keys": keys, "count": len(keys)})
		return string(b), nil

	case "compose_listing":
		if ik := str("idempotency_key"); ik != "" {
			idemMu.Lock()
			cached, ok := idemCache["compose_listing:"+ik]
			idemMu.Unlock()
			if ok {
				return cached, nil
			}
		}
		paths, perr := collectMediaPaths(args)
		if perr != nil {
			return "", jsonErr("invalid_input", perr.Error(), nil)
		}
		latVal, hasLat := args["latitude"]
		lngVal, hasLng := args["longitude"]
		if !hasLat || !hasLng || latVal == nil || lngVal == nil {
			lat, lng, gerr := client.GeocodeAddress(ctx, str("address_line1"), str("city"))
			if gerr != nil {
				return "", jsonErr("geocode_failed", "latitude/longitude missing and auto-geocode failed: "+gerr.Error(), nil)
			}
			latVal, lngVal = lat, lng
		}
		if dry, ok := args["dry_run"].(bool); ok && dry {
			b, _ := json.Marshal(map[string]any{
				"dry_run":     true,
				"valid":       true,
				"latitude":    latVal,
				"longitude":   lngVal,
				"files_count": len(paths),
				"files":       paths,
			})
			return string(b), nil
		}
		var keys []string
		var uploaded []map[string]any
		if len(paths) > 0 {
			var uerr error
			uploaded, keys, uerr = uploadBatch(ctx, cli, tok, "listing", paths)
			if uerr != nil {
				return "", jsonErr("upload_failed", uerr.Error(), nil)
			}
		}
		payload := map[string]any{}
		for k, v := range args {
			if k != "file_paths" && k != "directory" && k != "file_path" && k != "dry_run" && k != "idempotency_key" {
				payload[k] = v
			}
		}
		payload["latitude"] = latVal
		payload["longitude"] = lngVal
		if len(keys) > 0 {
			payload["images"] = keys
		}
		rawCreate, cerr := cli.Do(ctx, "POST", "/listings", payload, tok)
		if cerr != nil {
			return "", jsonErr("api_error", cerr.Error(), nil)
		}
		var cr struct {
			Data struct {
				ListingID string `json:"listing_id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rawCreate, &cr)
		if cr.Data.ListingID != "" {
			_, _ = cli.Do(ctx, "POST", "/listings/"+cr.Data.ListingID+"/publish", nil, tok)
		}
		outObj := map[string]any{"listing_id": cr.Data.ListingID, "published": cr.Data.ListingID != "", "latitude": latVal, "longitude": lngVal, "uploaded": uploaded}
		if wb := webBaseURL(cfg.WebLoginURL); wb != "" && cr.Data.ListingID != "" {
			outObj["web_url"] = wb + "/listings/" + cr.Data.ListingID
		}
		b, _ := json.Marshal(outObj)
		if ik := str("idempotency_key"); ik != "" {
			idemMu.Lock()
			idemCache["compose_listing:"+ik] = string(b)
			idemMu.Unlock()
		}
		return string(b), nil

	case "search_listings":
		method, path = "GET", "/search/listings"+client.BuildQuery(map[string]any{
			"q": args["q"], "city": args["city"], "locality": args["locality"], "region": args["region"],
			"property_type": args["property_type"], "rent_min": args["rent_min"], "rent_max": args["rent_max"],
			"bedrooms_min": args["bedrooms_min"], "furnishing": args["furnishing"], "available_from": args["available_from"], "pets": args["pets"],
			"sort": args["sort"], "limit": args["limit"], "cursor": args["cursor"], "user_search": "true",
		})
	case "nearby_listings":
		method, path = "GET", "/search/listings"+client.BuildQuery(map[string]any{
			"lat": args["lat"], "lng": args["lng"], "limit": args["limit"],
			"property_type": args["property_type"], "rent_max": args["rent_max"], "sort": "distance",
		})
	case "list_localities":
		country := strings.ToLower(strings.TrimSpace(str("country")))
		if country == "" {
			country = "india"
		}
		state := strings.TrimSpace(str("state"))
		city := strings.TrimSpace(str("city"))
		if state != "" && city != "" {
			method, path = "GET", "/search/places/"+url.PathEscape(country)+"/"+url.PathEscape(state)+"/"+url.PathEscape(city)
		} else if state != "" {
			method, path = "GET", "/search/places/"+url.PathEscape(country)+"/"+url.PathEscape(state)
		} else {
			method, path = "GET", "/search/places/"+url.PathEscape(country)
		}
	case "get_listing":
		method, path = "GET", "/listings/"+str("id")
	case "my_listings":
		method, path = "GET", "/listings"
	case "create_listing":
		if ik := str("idempotency_key"); ik != "" {
			idemMu.Lock()
			cached, ok := idemCache["create_listing:"+ik]
			idemMu.Unlock()
			if ok {
				return cached, nil
			}
		}
		payload := map[string]any{}
		for k, v := range args {
			if k != "idempotency_key" {
				payload[k] = v
			}
		}
		if payload["latitude"] == nil || payload["longitude"] == nil {
			lat, lng, gerr := client.GeocodeAddress(ctx, str("address_line1"), str("city"))
			if gerr != nil {
				return "", jsonErr("geocode_failed", "latitude/longitude missing and auto-geocode failed: "+gerr.Error(), nil)
			}
			payload["latitude"] = lat
			payload["longitude"] = lng
		}
		raw, cerr := cli.Do(ctx, "POST", "/listings", payload, tok)
		if cerr != nil {
			return "", jsonErr("api_error", cerr.Error(), nil)
		}
		if ik := str("idempotency_key"); ik != "" {
			idemMu.Lock()
			idemCache["create_listing:"+ik] = string(raw)
			idemMu.Unlock()
		}
		return string(raw), nil
	case "duplicate_listing":
		raw, err := cli.Do(ctx, "GET", "/listings/"+str("id"), nil, tok)
		if err != nil {
			return "", jsonErr("api_error", err.Error(), nil)
		}
		var env struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(raw, &env)
		src := env.Data
		if src == nil {
			return "", jsonErr("not_found", "source listing not found", nil)
		}
		clone := map[string]any{}
		for _, k := range []string{"name", "description", "property_type", "rent_amount", "deposit", "rent_period", "city", "address_line1", "latitude", "longitude", "bedrooms", "bathrooms", "area_sqft", "furnishing", "amenities", "images"} {
			if v, ok := src[k]; ok && v != nil {
				clone[k] = v
			}
		}
		if patch, ok := args["patch"].(map[string]any); ok {
			for k, v := range patch {
				clone[k] = v
			}
		}
		method, path, body = "POST", "/listings", clone
	case "update_images":
		method, path, body = "PATCH", "/listings/"+str("id"), map[string]any{"images": args["images"]}
	case "update_listing":
		method, path, body = "PATCH", "/listings/"+str("id"), args["patch"]
	case "publish_listing":
		method, path = "POST", "/listings/"+str("id")+"/publish"
	case "pause_listing":
		method, path = "POST", "/listings/"+str("id")+"/pause"
	case "delete_listing":
		method, path = "DELETE", "/listings/"+str("id")

	case "search_spots", "nearby_spots":
		method, path = "GET", "/spots/nearby"+client.BuildQuery(map[string]any{
			"lat": args["lat"], "lng": args["lng"], "radius_km": args["radius_km"], "q": args["q"], "category": args["category"],
		})
	case "get_spot":
		method, path = "GET", "/spots/"+str("id")
	case "my_spots":
		method, path = "GET", "/spots/mine"
	case "create_spot":
		method, path, body = "POST", "/spots", args
	case "update_spot":
		method, path, body = "PATCH", "/spots/"+str("id"), args["patch"]
	case "submit_spot":
		method, path = "POST", "/spots/"+str("id")+"/submit"
	case "report_spot":
		method, path, body = "POST", "/spots/"+str("id")+"/report", map[string]any{"reason": args["reason"], "details": args["details"]}

	case "preview_listing":
		raw, err := cli.Do(ctx, "GET", "/listings/"+idStr("id"), nil, tok)
		if err != nil {
			return "", jsonErr("api_error", err.Error(), nil)
		}
		var env struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(raw, &env)
		d := env.Data
		if d == nil {
			return string(raw), nil
		}
		imgCount := 0
		if imgs, ok := d["images"].([]any); ok {
			imgCount = len(imgs)
		}
		prevObj := map[string]any{
			"id":            d["id"],
			"name":          d["name"],
			"rent_amount":   d["rent_amount"],
			"city":          d["city"],
			"address_line1": d["address_line1"],
			"latitude":      d["latitude"],
			"longitude":     d["longitude"],
			"images_count":  imgCount,
			"status":        d["status"],
		}
		if wb := webBaseURL(cfg.WebLoginURL); wb != "" {
			prevObj["web_url"] = wb + "/listings/" + idStr("id")
		}
		b, _ := json.Marshal(prevObj)
		return string(b), nil

	case "get_availability":
		lid := idStr("listing_id")
		rawL, err := cli.Do(ctx, "GET", "/listings/"+lid, nil, tok)
		if err != nil {
			return "", jsonErr("api_error", err.Error(), nil)
		}
		var lEnv struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rawL, &lEnv)
		isBooked, _ := lEnv.Data["is_booked"].(bool)
		statusStr := fmt.Sprintf("%v", lEnv.Data["status"])
		b, _ := json.Marshal(map[string]any{
			"listing_id": lid,
			"available":  !isBooked && statusStr != "paused",
			"is_booked":  isBooked,
			"status":     statusStr,
		})
		return string(b), nil

	case "create_booking", "compose_booking":
		if ik := str("idempotency_key"); ik != "" {
			idemMu.Lock()
			cached, ok := idemCache["booking:"+ik]
			idemMu.Unlock()
			if ok {
				return cached, nil
			}
		}
		payload := map[string]any{
			"listing_id":  args["listing_id"],
			"rent_amount": fmt.Sprintf("%v", args["rent_amount"]),
			"deposit":     fmt.Sprintf("%v", args["deposit"]),
			"start_date":  args["start_date"],
		}
		if note := str("special_instructions"); note != "" {
			payload["special_instructions"] = note
		}
		raw, cerr := cli.Do(ctx, "POST", "/booking", payload, tok)
		if cerr != nil {
			return "", jsonErr("api_error", cerr.Error(), nil)
		}
		if ik := str("idempotency_key"); ik != "" {
			idemMu.Lock()
			idemCache["booking:"+ik] = string(raw)
			idemMu.Unlock()
		}
		return string(raw), nil
	case "list_bookings_by_range":
		raw, err := cli.Do(ctx, "GET", "/booking", nil, tok)
		if err != nil {
			return "", jsonErr("api_error", err.Error(), nil)
		}
		var env struct {
			Data []map[string]any `json:"data"`
		}
		_ = json.Unmarshal(raw, &env)
		from, to := str("start_date"), str("end_date")
		matched := make([]map[string]any, 0)
		for _, item := range env.Data {
			sd := fmt.Sprintf("%v", item["start_date"])
			if len(sd) >= 10 {
				sd = sd[:10]
			}
			if (from == "" || sd >= from) && (to == "" || sd <= to) {
				matched = append(matched, item)
			}
		}
		b, _ := json.Marshal(map[string]any{"bookings": matched, "count": len(matched)})
		return string(b), nil
	case "update_booking_status":
		id := idStr("id")
		switch strings.ToLower(str("status")) {
		case "accepted":
			method, path = "POST", "/booking/"+id+"/accept"
		case "rejected":
			method, path, body = "POST", "/booking/"+id+"/reject", map[string]any{"reason": args["reason"]}
		case "completed":
			method, path = "POST", "/booking/"+id+"/complete"
		case "cancelled", "canceled":
			method, path = "PATCH", "/booking/"+id+"/cancel"
		default:
			return "", jsonErr("invalid_status", "status must be accepted|rejected|completed|cancelled", nil)
		}
	case "my_bookings":
		method, path = "GET", "/booking"
	case "get_booking":
		method, path = "GET", "/booking/"+idStr("id")
	case "accept_booking":
		method, path = "POST", "/booking/"+idStr("id")+"/accept"
	case "reject_booking":
		method, path, body = "POST", "/booking/"+idStr("id")+"/reject", map[string]any{"reason": args["reason"]}
	case "complete_booking":
		method, path = "POST", "/booking/"+idStr("id")+"/complete"
	case "cancel_booking":
		method, path = "PATCH", "/booking/"+idStr("id")+"/cancel"

	case "unread_count":
		rawC, _ := cli.Do(ctx, "GET", "/chat/conversations/count", nil, tok)
		rawN, _ := cli.Do(ctx, "GET", "/notifications", nil, tok)
		var cEnv, nEnv map[string]any
		_ = json.Unmarshal(rawC, &cEnv)
		_ = json.Unmarshal(rawN, &nEnv)
		b, _ := json.Marshal(map[string]any{"conversations": cEnv["data"], "notifications": nEnv["data"]})
		return string(b), nil
	case "search_messages":
		rawM, err := cli.Do(ctx, "GET", "/chat/conversations/"+idStr("conversation_id")+"/messages", nil, tok)
		if err != nil {
			return "", jsonErr("api_error", err.Error(), nil)
		}
		var mEnv struct {
			Data []map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rawM, &mEnv)
		q := strings.ToLower(strings.TrimSpace(str("q")))
		matched := make([]map[string]any, 0)
		for _, m := range mEnv.Data {
			if strings.Contains(strings.ToLower(fmt.Sprintf("%v", m["body"])), q) {
				matched = append(matched, m)
			}
		}
		b, _ := json.Marshal(map[string]any{"messages": matched, "count": len(matched)})
		return string(b), nil
	case "list_conversations":
		method, path = "GET", "/chat/conversations"
	case "list_messages":
		method, path = "GET", "/chat/conversations/"+idStr("conversation_id")+"/messages"
	case "send_message":
		method, path, body = "POST", "/chat/conversations/"+idStr("conversation_id")+"/messages", map[string]any{"body": args["body"]}
	case "create_direct_chat":
		method, path, body = "POST", "/chat/direct", map[string]any{"other_user_id": args["other_user_id"]}
	case "list_notifications":
		method, path = "GET", "/notifications"
	case "mark_notification_read":
		method, path = "POST", "/notifications/"+idStr("id")+"/read"

	case "get_rating_config":
		method, path = "GET", "/ratings/config/"+str("target_type")
	case "get_rating_summary":
		method, path = "GET", "/ratings/"+str("target_type")+"/"+str("target_id")+"/summary"
	case "list_reviews":
		method, path = "GET", "/ratings/"+str("target_type")+"/"+str("target_id")
	case "submit_review":
		method, path, body = "POST", "/ratings", args
	case "rate_listing":
		method, path, body = "POST", "/ratings", map[string]any{
			"target_type":    "listing",
			"target_id":      idStr("listing_id"),
			"overall_rating": args["rating"],
			"comment":        str("comment"),
		}
	case "places_overview":
		method, path = "GET", "/search/places"

	default:
		return "", jsonErr("unknown_tool", "unknown tool: "+name, nil)
	}

	raw, err := cli.Do(ctx, method, path, body, tok)
	if err != nil {
		return "", jsonErr("api_error", err.Error(), nil)
	}
	return string(raw), nil
}

func handleRPC(ctx context.Context, cfg config.Config, cli *client.HemelinClient, req rpcRequest, overrideSTS string) *rpcResponse {
	switch req.Method {
	case "initialize":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]any{"name": "hemelin-mcp", "version": "1.1.0"},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			},
		}
	case "notifications/initialized":
		return nil
	case "tools/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": allTools()},
		}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		text, err := callTool(ctx, cfg, cli, p.Name, p.Arguments, overrideSTS)
		if err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": err.Error()}},
				},
			}
		}
		resObj := map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
		}
		var parsed any
		if json.Unmarshal([]byte(text), &parsed) == nil {
			resObj["structuredContent"] = parsed
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  resObj,
		}
	default:
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}}
	}
}

func printUsage() {
	fmt.Println(`hemelin-mcp — Hemelin MCP Server (stdio & HTTP)

Quick Start:
  hemelin-mcp --login               Start callback server, print web_login_url, and wait for browser auth
  hemelin-mcp --set-sts <hm_sts>    Exchange and save a manual STS key from /mcp/keys
  hemelin-mcp --status              Show current session status and configured URLs
  hemelin-mcp --version             Print version
  hemelin-mcp                       Start MCP server (stdio by default, or HTTP when MCP_TRANSPORT=http)

Environment:
  HEMELIN_API_URL   Backend API base URL (default: http://localhost:4444)
  WEB_LOGIN_URL     Web auth page URL (default: http://localhost:5173/mcp/auth)
  HEMELIN_STS_KEY   Optional pre-configured STS key`)
}

func runCLIFlag(cfg config.Config, cli *client.HemelinClient, args []string) (handled bool, exitCode int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "--help", "-h", "help":
		printUsage()
		return true, 0
	case "--version", "-v", "version":
		fmt.Println("hemelin-mcp", mcpVersion)
		return true, 0
	case "--status":
		_, err := cli.EnsureToken(context.Background(), "", true)
		out, _ := json.Marshal(map[string]any{
			"authenticated": err == nil,
			"api_url":       cfg.APIURL,
			"web_login_url": cfg.WebLoginURL,
		})
		fmt.Println(string(out))
		return true, 0
	case "--set-sts":
		if len(args) < 2 || strings.TrimSpace(args[1]) == "" {
			fmt.Fprintln(os.Stderr, `{"error":"missing_sts_key","message":"usage: hemelin-mcp --set-sts hm_sts_..."}`)
			return true, 1
		}
		if _, err := cli.ExchangeSTS(context.Background(), args[1]); err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
			fmt.Fprintln(os.Stderr, string(out))
			return true, 1
		}
		out, _ := json.Marshal(map[string]any{"ok": true, "authenticated": true, "api_url": cfg.APIURL})
		fmt.Println(string(out))
		return true, 0
	case "--login":
		cb := ensureCallbackServer(cfg, cli)
		loginURL := cfg.WebLoginURL
		if cb != "" {
			loginURL = cfg.WebLoginURL + "?callback=" + url.QueryEscape(cb)
		}
		out, _ := json.Marshal(map[string]any{
			"web_login_url": loginURL,
			"callback_url":  cb,
			"instructions":  "Give web_login_url to the user as a clickable link. Waiting up to 5 minutes for browser authorization...",
		})
		fmt.Println(string(out))
		select {
		case <-cbDone:
			okOut, _ := json.Marshal(map[string]any{"ok": true, "authenticated": true})
			fmt.Println(string(okOut))
			return true, 0
		case <-time.After(5 * time.Minute):
			fmt.Fprintln(os.Stderr, `{"ok":false,"error":"login_timeout","message":"Timed out waiting for browser authorization. Ask user for a manual STS key from /mcp/keys and run --set-sts."}`)
			return true, 1
		}
	default:
		return false, 0
	}
}

func main() {
	cfg := config.Load()
	cli := client.New(cfg.APIURL, cfg.DefaultSTS)

	if handled, code := runCLIFlag(cfg, cli, os.Args[1:]); handled {
		os.Exit(code)
	}

	if cfg.Transport == "http" {
		mux := http.NewServeMux()
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"service":"hemelin-mcp"}`))
		})
		mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			var req rpcRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			overrideSTS := strings.TrimSpace(r.Header.Get("X-Hemelin-STS-Key"))
			if overrideSTS == "" {
				auth := strings.TrimSpace(r.Header.Get("Authorization"))
				if strings.HasPrefix(auth, "Bearer ") {
					overrideSTS = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
				}
			}
			resp := handleRPC(r.Context(), cfg, cli, req, overrideSTS)
			w.Header().Set("Content-Type", "application/json")
			if resp != nil {
				_ = json.NewEncoder(w).Encode(resp)
			}
		})
		addr := cfg.Host + ":" + cfg.Port
		log.Printf("hemelin-mcp listening on http://%s/mcp (API: %s)", addr, cfg.APIURL)
		log.Fatal(http.ListenAndServe(addr, mux))
	}

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		resp := handleRPC(context.Background(), cfg, cli, req, "")
		if resp != nil {
			_ = enc.Encode(resp)
		}
	}
	if err := sc.Err(); err != nil {
		log.Printf("stdin scanner error: %v", err)
	}
}
