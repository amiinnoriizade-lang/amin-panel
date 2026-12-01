package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type serverLocation struct {
	IP          string `json:"ip"`
	Country     string `json:"country"`
	CountryCode string `json:"countryCode"`
	City        string `json:"city"`
	Region      string `json:"region,omitempty"`
	ISP         string `json:"isp,omitempty"`
	DetectedAt  time.Time `json:"detectedAt"`
}

type ipWhoResponse struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	IP          string `json:"ip"`
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	City        string `json:"city"`
	Region      string `json:"region"`
	Connection  struct { ISP string `json:"isp"` } `json:"connection"`
}

var locationCache struct {
	sync.Mutex
	value serverLocation
	expires time.Time
}

var locationHTTPClient = &http.Client{Timeout: 4 * time.Second}

func detectServerLocation(ctx context.Context) (serverLocation, error) {
	locationCache.Lock()
	if time.Now().Before(locationCache.expires) && locationCache.value.IP != "" {
		v := locationCache.value
		locationCache.Unlock()
		return v, nil
	}
	locationCache.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://ipwho.is/", nil)
	if err != nil { return serverLocation{}, err }
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AMIN-PANEL-server-location/1")
	resp, err := locationHTTPClient.Do(req)
	if err != nil { return serverLocation{}, err }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK { return serverLocation{}, errors.New("IP geolocation provider unavailable") }

	var data ipWhoResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil { return serverLocation{}, err }
	if !data.Success { if strings.TrimSpace(data.Message) == "" { data.Message = "IP geolocation failed" }; return serverLocation{}, errors.New(data.Message) }
	ip := net.ParseIP(strings.TrimSpace(data.IP))
	if !isPublicServerIP(ip) {
		return serverLocation{}, errors.New("provider did not return a public server IP")
	}
	if len(data.CountryCode) != 2 || strings.TrimSpace(data.Country) == "" {
		return serverLocation{}, errors.New("provider returned incomplete country information")
	}
	value := serverLocation{IP: ip.String(), Country: strings.TrimSpace(data.Country), CountryCode: strings.ToUpper(data.CountryCode), City: strings.TrimSpace(data.City), Region: strings.TrimSpace(data.Region), ISP: strings.TrimSpace(data.Connection.ISP), DetectedAt: time.Now().UTC()}
	locationCache.Lock()
	locationCache.value = value
	locationCache.expires = time.Now().Add(15 * time.Minute)
	locationCache.Unlock()
	return value, nil
}

func serverLocationHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	value, err := detectServerLocation(ctx)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{"error":"server location could not be detected", "details":err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func isPublicServerIP(ip net.IP) bool {
	return ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsMulticast()
}
