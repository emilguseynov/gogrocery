package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/handler"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

const readmePath = "../../README.md"

func readReadme(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatalf("read root README.md: %v", err)
	}
	return string(data)
}

// newRoutes registers the same handlers as main.
func newRoutes() *http.ServeMux {
	catalog := service.NewCatalog(repository.NewSampleCatalog())
	orderRepo := repository.NewOrderMemory()
	cartService := service.NewCart(repository.NewCartMemory(), orderRepo, &catalog)
	paymentService := service.NewPayment(repository.NewPaymentMemory(), orderRepo)
	deliveryService := service.NewDelivery(orderRepo)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	catalogHandler := handler.NewCatalog(&catalog)
	catalogHandler.Register(mux)
	cartHandler := handler.NewCart(&cartService)
	cartHandler.Register(mux)
	paymentHandler := handler.NewPayment(&paymentService)
	paymentHandler.Register(mux)
	deliveryHandler := handler.NewDelivery(&deliveryService)
	deliveryHandler.Register(mux)
	return mux
}

type curlExample struct {
	command string
	method  string
	path    string
}

var (
	curlURL     = regexp.MustCompile(`(?:https?://)?(?:localhost|127\.0\.0\.1):8080(/[^\s'"]*)?`)
	curlMethod  = regexp.MustCompile(`(?:-X|--request)\s+([A-Z]+)`)
	curlHasBody = regexp.MustCompile(`(?:^|\s)(?:-d|--data(?:-raw)?|--json)(?:\s|=)`)
)

// curlExamples returns every curl command in the README that targets the local server.
// Backslash-continued lines are joined into one command.
func curlExamples(t *testing.T, readme string) []curlExample {
	t.Helper()
	joined := strings.ReplaceAll(readme, "\\\n", " ")

	var examples []curlExample
	for _, line := range strings.Split(joined, "\n") {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, "curl ")
		if idx < 0 {
			continue
		}
		command := line[idx:]
		match := curlURL.FindStringSubmatch(command)
		if match == nil {
			continue
		}
		path := match[1]
		if path == "" {
			path = "/"
		}

		method := http.MethodGet
		if m := curlMethod.FindStringSubmatch(command); m != nil {
			method = m[1]
		} else if curlHasBody.MatchString(command) {
			method = http.MethodPost
		}
		examples = append(examples, curlExample{command: command, method: method, path: path})
	}
	return examples
}

func TestReadmeRunInstructions(t *testing.T) {
	readme := readReadme(t)

	for _, want := range []string{"go run ./cmd/api", "HTTP_ADDR", ":8080", "/healthz"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README does not mention %q", want)
		}
	}

	if !regexp.MustCompile(`(?i)in[- ]memory`).MatchString(readme) {
		t.Error("README does not say the data is in memory")
	}
	if !regexp.MustCompile(`(?i)restart`).MatchString(readme) {
		t.Error("README does not say the data resets on restart")
	}
}

func TestReadmeSampleDataAndIdentities(t *testing.T) {
	readme := readReadme(t)

	identities := []struct {
		header string
		id     int64
	}{
		{"X-Dev-Customer-Id", domain.DevCustomerID},
		{"X-Dev-Employee-Id", domain.DevEmployeeID},
		{"X-Dev-Operator-Id", domain.DevOperatorID},
	}
	for _, identity := range identities {
		pattern := regexp.MustCompile(regexp.QuoteMeta(identity.header) + `:\s*` + strconv.FormatInt(identity.id, 10) + `\b`)
		if !pattern.MatchString(readme) {
			t.Errorf("README does not show %s: %d", identity.header, identity.id)
		}
	}

	catalog := repository.NewSampleCatalog()
	stores, err := catalog.Stores(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range stores {
		if !strings.Contains(readme, store.Name) {
			t.Errorf("README does not list sample store %q (id %d)", store.Name, store.ID)
		}
	}

	zeroStock := ""
	for _, store := range stores {
		offers, err := catalog.OffersByStore(context.Background(), store.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, offer := range offers {
			if offer.Active && offer.Quantity == 0 {
				product, ok, err := catalog.Product(context.Background(), offer.ProductID)
				if err != nil {
					t.Fatal(err)
				}
				if ok {
					zeroStock = product.Name
				}
			}
		}
	}
	if zeroStock == "" {
		t.Fatal("sample catalog has no zero-stock offer")
	}
	if !strings.Contains(readme, zeroStock) {
		t.Errorf("README does not name the zero-stock sample product %q", zeroStock)
	}

	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`"succeed"\s*:\s*true`),
		regexp.MustCompile(`"succeed"\s*:\s*false`),
		regexp.MustCompile(regexp.QuoteMeta(string(domain.OrderOutForDelivery))),
		regexp.MustCompile(`\b` + regexp.QuoteMeta(string(domain.OrderDelivered)) + `\b`),
	} {
		if !want.MatchString(readme) {
			t.Errorf("README has no example matching %s", want)
		}
	}
}

func TestReadmeCurlExamplesMatchRoutes(t *testing.T) {
	readme := readReadme(t)
	examples := curlExamples(t, readme)
	if len(examples) == 0 {
		t.Fatal("README has no curl examples against localhost:8080")
	}

	required := []string{
		"GET /healthz",
		"GET /stores",
		"GET /stores/{id}/products",
		"POST /carts",
		"POST /carts/{id}/items",
		"POST /carts/{id}/checkout",
		"POST /orders/{id}/processing",
		"POST /orders/{id}/fulfillment",
		"POST /orders/{id}/payment",
		"POST /orders/{id}/delivery",
	}
	identityFor := map[string]string{
		"POST /carts":                   "X-Dev-Customer-Id",
		"GET /carts/{id}":               "X-Dev-Customer-Id",
		"POST /carts/{id}/items":        "X-Dev-Customer-Id",
		"POST /carts/{id}/checkout":     "X-Dev-Customer-Id",
		"POST /orders/{id}/payment":     "X-Dev-Customer-Id",
		"GET /orders/{id}/payment":      "X-Dev-Customer-Id",
		"POST /orders/{id}/processing":  "X-Dev-Employee-Id",
		"POST /orders/{id}/fulfillment": "X-Dev-Employee-Id",
		"POST /orders/{id}/delivery":    "X-Dev-Operator-Id",
	}

	mux := newRoutes()
	seen := map[string]bool{}
	for _, example := range examples {
		req := httptest.NewRequest(example.method, example.path, nil)
		_, pattern := mux.Handler(req)
		if pattern == "" {
			t.Errorf("curl example %s %s matches no route: %s", example.method, example.path, example.command)
			continue
		}
		seen[pattern] = true

		if header, ok := identityFor[pattern]; ok && !strings.Contains(example.command, header+":") {
			t.Errorf("curl example for %s does not send %s: %s", pattern, header, example.command)
		}
	}

	for _, pattern := range required {
		if !seen[pattern] {
			t.Errorf("README has no curl example for %s", pattern)
		}
	}
}
