package events

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mira-stream/api/internal/ids"
)

const (
	MaxBatchSize       = 50
	maxMetadataKeys    = 10
	maxMetadataBytes   = 1024
	maxMetadataKeyLen  = 32
	maxMetadataTextLen = 100
	maxPageLen         = 200
)

var intLimits = map[string][2]int{
	"quantity":     {0, 99},
	"cart_items":   {0, 999},
	"cart_value":   {0, 10000000},
	"idle_seconds": {1, 86400},
}

var paymentMethods = map[string]bool{"cod": true, "upi": true, "card": true, "emi": true}

var exitSignals = map[string]bool{"pointer": true, "tab_hidden": true}

var needsProductID = map[string]bool{
	ProductView: true, ProductClick: true, AddToCart: true, RemoveFromCart: true, CartUpdate: true,
}

var requiredMetadata = map[string][]string{
	Search:                {"query"},
	AddToCart:             {"quantity", "cart_items", "cart_value"},
	RemoveFromCart:        {"quantity", "cart_items", "cart_value"},
	CartUpdate:            {"quantity", "cart_items", "cart_value"},
	CheckoutStart:         {"cart_items", "cart_value"},
	Purchase:              {"cart_items", "cart_value", "payment_method"},
	Idle:                  {"idle_seconds"},
	InterventionShown:     {"intervention_id", "intervention_type"},
	InterventionClicked:   {"intervention_id", "intervention_type"},
	InterventionDismissed: {"intervention_id", "intervention_type"},
}

func ValidateBatch(batch Batch, sessionID string, now time.Time) []string {
	if len(batch.Events) == 0 || len(batch.Events) > MaxBatchSize {
		return []string{fmt.Sprintf("a batch must contain between 1 and %d events", MaxBatchSize)}
	}

	var problems []string
	seenIDs := map[string]bool{}
	for i, event := range batch.Events {
		eventProblems := validateEvent(event, sessionID, now)
		if seenIDs[event.EventID] {
			eventProblems = append(eventProblems, "event_id appears twice in this batch")
		}
		seenIDs[event.EventID] = true

		for _, problem := range eventProblems {
			problems = append(problems, fmt.Sprintf("events[%d]: %s", i, problem))
		}
	}
	return problems
}

func validateEvent(event Event, sessionID string, now time.Time) []string {
	var problems []string

	if !ids.IsEventID(event.EventID) {
		problems = append(problems, "event_id is invalid")
	}
	if event.SessionID != sessionID {
		problems = append(problems, "session_id does not match the session token")
	}
	if !knownTypes[event.EventType] {
		problems = append(problems, "event_type is not supported")
	}
	if event.Timestamp.After(now.Add(5*time.Minute)) || event.Timestamp.Before(now.Add(-24*time.Hour)) {
		problems = append(problems, "timestamp must be within the last 24 hours")
	}
	if event.Page != "" && (len(event.Page) > maxPageLen || !strings.HasPrefix(event.Page, "/")) {
		problems = append(problems, "page must start with / and be at most 200 characters")
	}
	if event.ProductID != "" && !ids.IsProductID(event.ProductID) {
		problems = append(problems, "product_id is invalid")
	}

	problems = append(problems, validateRequiredFields(event)...)
	problems = append(problems, validateMetadata(event.Metadata)...)
	return problems
}

func validateRequiredFields(event Event) []string {
	var problems []string

	if event.EventType == PageView && event.Page == "" {
		problems = append(problems, "page is required for PAGE_VIEW")
	}
	if needsProductID[event.EventType] && event.ProductID == "" {
		problems = append(problems, "product_id is required for "+event.EventType)
	}
	for _, key := range requiredMetadata[event.EventType] {
		if _, ok := event.Metadata[key]; !ok {
			problems = append(problems, "metadata."+key+" is required for "+event.EventType)
		}
	}
	return problems
}

func validateMetadata(metadata map[string]any) []string {
	if len(metadata) == 0 {
		return nil
	}

	var problems []string
	if len(metadata) > maxMetadataKeys {
		problems = append(problems, "metadata can have at most 10 keys")
	}
	if encoded, _ := json.Marshal(metadata); len(encoded) > maxMetadataBytes {
		problems = append(problems, "metadata must be at most 1 KB")
	}

	for _, key := range slices.Sorted(maps.Keys(metadata)) {
		if problem := validateMetadataValue(metadata, key); problem != "" {
			problems = append(problems, problem)
		}
	}
	return problems
}

func validateMetadataValue(metadata map[string]any, key string) string {
	if len(key) > maxMetadataKeyLen {
		return "metadata keys must be at most 32 characters"
	}

	switch value := metadata[key].(type) {
	case string:
		if utf8.RuneCountInString(value) > maxMetadataTextLen {
			return "metadata." + key + " must be at most 100 characters"
		}
	case float64, bool:
	default:
		return "metadata." + key + " must be a string, number or boolean"
	}

	if limits, ok := intLimits[key]; ok {
		number, isWhole := MetadataInt(metadata, key)
		if !isWhole || number < limits[0] || number > limits[1] {
			return fmt.Sprintf("metadata.%s must be a whole number between %d and %d", key, limits[0], limits[1])
		}
	}

	switch key {
	case "query":
		query, ok := MetadataString(metadata, key)
		if !ok || query == "" || utf8.RuneCountInString(query) > 50 {
			return "metadata.query must be text of 1 to 50 characters"
		}
	case "payment_method":
		method, _ := MetadataString(metadata, key)
		if !paymentMethods[method] {
			return "metadata.payment_method must be cod, upi, card or emi"
		}
	case "signal":
		signal, _ := MetadataString(metadata, key)
		if !exitSignals[signal] {
			return "metadata.signal must be pointer or tab_hidden"
		}
	case "intervention_id":
		interventionID, _ := MetadataString(metadata, key)
		if !ids.IsInterventionID(interventionID) {
			return "metadata.intervention_id is invalid"
		}
	case "intervention_type":
		interventionType, _ := MetadataString(metadata, key)
		if !IsInterventionType(interventionType) {
			return "metadata.intervention_type is not supported"
		}
	}
	return ""
}
