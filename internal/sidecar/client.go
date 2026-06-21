package sidecar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// DetectResult mirrors the Python sidecar's /detect response.
type DetectResult struct {
	Persons []PersonDet        `json:"persons"`
	Faces   []FaceDet          `json:"faces"`
	Poses   []PoseDet          `json:"poses"`
	Timings map[string]float64 `json:"timings"`
	Counts  map[string]int     `json:"counts"`
}

type PersonDet struct {
	BBox       [4]float64 `json:"bbox"`
	Confidence float64    `json:"confidence"`
}

type FaceDet struct {
	BBox       [4]float64    `json:"bbox"`
	Keypoints  [5][2]float64 `json:"keypoints"`
	Confidence float64       `json:"confidence"`
}

type PoseDet struct {
	Keypoints  [17][3]float64 `json:"keypoints"`
	Confidence float64        `json:"confidence"`
}

// RecognizeResult mirrors the sidecar's /recognize response.
type RecognizeResult struct {
	Embedding []float32          `json:"embedding"`
	Timings   map[string]float64 `json:"timings"`
}

type ModelStatus struct {
	Ready    bool   `json:"ready"`
	GPU      bool   `json:"gpu"`
	Mode     string `json:"mode"`
	Device   string `json:"device"`
	DeviceID string `json:"device_id"`
	Backend  string `json:"backend"`
	Provider string `json:"provider"`
	Error    string `json:"error"`
}

// StatusResult mirrors the sidecar's /status response.
type StatusResult struct {
	Ready    bool                   `json:"ready"`
	GPU      bool                   `json:"gpu"`
	Mode     string                 `json:"mode"`
	Backend  string                 `json:"backend"`
	Device   string                 `json:"device"`
	DeviceID string                 `json:"device_id"`
	Config   map[string]string      `json:"config"`
	Models   map[string]ModelStatus `json:"models"`
	Error    string                 `json:"error"`
	Uptime   float64                `json:"uptime"`
}

// Client communicates with the Python sidecar inference service.
type Client struct {
	BaseURL    string
	httpClient *http.Client
}

func NewClient(host string, port int) *Client {
	return &Client{
		BaseURL:    fmt.Sprintf("http://%s:%d", host, port),
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Detect sends a JPEG frame to the sidecar for person/face/pose detection.
func (c *Client) Detect(jpegData []byte) (*DetectResult, error) {
	url := c.BaseURL + "/detect"
	resp, err := c.httpClient.Post(url, "application/octet-stream", bytes.NewReader(jpegData))
	if err != nil {
		return nil, fmt.Errorf("sidecar detect: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sidecar detect status %d: %s", resp.StatusCode, string(body))
	}

	var result DetectResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sidecar detect decode: %w", err)
	}
	return &result, nil
}

// Recognize sends a face crop JPEG to the sidecar for feature extraction.
func (c *Client) Recognize(faceJPEG []byte) (*RecognizeResult, error) {
	url := c.BaseURL + "/recognize"
	resp, err := c.httpClient.Post(url, "application/octet-stream", bytes.NewReader(faceJPEG))
	if err != nil {
		return nil, fmt.Errorf("sidecar recognize: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sidecar recognize status %d: %s", resp.StatusCode, string(body))
	}

	var result RecognizeResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sidecar recognize decode: %w", err)
	}
	return &result, nil
}

func (c *Client) RecognizeBody(bodyJPEG []byte) (*RecognizeResult, error) {
	url := c.BaseURL + "/recognize-body"
	resp, err := c.httpClient.Post(url, "application/octet-stream", bytes.NewReader(bodyJPEG))
	if err != nil {
		return nil, fmt.Errorf("sidecar recognize-body: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sidecar recognize-body status %d: %s", resp.StatusCode, string(body))
	}

	var result RecognizeResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sidecar recognize-body decode: %w", err)
	}
	return &result, nil
}

// Status checks if the sidecar is healthy and ready.
func (c *Client) Status() (*StatusResult, error) {
	url := c.BaseURL + "/status"
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("sidecar status: %w", err)
	}
	defer resp.Body.Close()

	var result StatusResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("sidecar status decode: %w", err)
	}
	return &result, nil
}

// WaitReady polls /status until the sidecar reports ready=true.
func (c *Client) WaitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr string
	for time.Now().Before(deadline) {
		st, err := c.Status()
		if err == nil && st.Ready {
			return nil
		}
		if err != nil {
			lastErr = err.Error()
		} else if st.Error != "" {
			lastErr = st.Error
		} else if st.Mode != "" {
			lastErr = fmt.Sprintf("mode=%s ready=%v gpu=%v", st.Mode, st.Ready, st.GPU)
		}
		time.Sleep(500 * time.Millisecond)
	}
	if lastErr != "" {
		return fmt.Errorf("sidecar not ready within %v: %s", timeout, lastErr)
	}
	return fmt.Errorf("sidecar not ready within %v", timeout)
}

// LifecycleManager manages the Python sidecar subprocess.
type LifecycleManager struct {
	cmd            *exec.Cmd
	client         *Client
	host           string
	port           int
	venvPath       string
	pythonBin      string
	maxRestart     int
	startupTimeout time.Duration
	backendMode    string
	gpuDeviceID    string
	restartCh      chan struct{}
}

type LifecycleConfig struct {
	Host           string
	Port           int
	VenvPath       string
	PythonBin      string
	MaxRestart     int
	StartupTimeout time.Duration
	BackendMode    string
	GPUDeviceID    string
}

func DefaultLifecycleConfig() LifecycleConfig {
	return LifecycleConfig{
		Host:           "127.0.0.1",
		Port:           9090,
		VenvPath:       "pyserver/venv",
		PythonBin:      "",
		MaxRestart:     3,
		StartupTimeout: 30 * time.Second,
		BackendMode:    "auto",
	}
}

func NewLifecycleManager(cfg LifecycleConfig) *LifecycleManager {
	client := NewClient(cfg.Host, cfg.Port)
	return &LifecycleManager{
		client:         client,
		host:           cfg.Host,
		port:           cfg.Port,
		venvPath:       cfg.VenvPath,
		pythonBin:      cfg.PythonBin,
		maxRestart:     cfg.MaxRestart,
		startupTimeout: cfg.StartupTimeout,
		backendMode:    cfg.BackendMode,
		gpuDeviceID:    cfg.GPUDeviceID,
		restartCh:      make(chan struct{}, 1),
	}
}

func (m *LifecycleManager) Client() *Client { return m.client }

func normalizeBackendEnv(mode string) string {
	switch mode {
	case "mac_coreml":
		return "coreml"
	case "nvidia_cuda":
		return "cuda"
	case "coreml", "cuda", "auto":
		return mode
	default:
		return "auto"
	}
}

func (m *LifecycleManager) buildCommand() *exec.Cmd {
	pythonBin := m.pythonBin
	if pythonBin == "" {
		pythonBin = m.venvPath + "/bin/python3"
	}
	cmd := exec.Command(pythonBin, "pyserver/server.py")
	cmd.Env = append(cmd.Environ(),
		fmt.Sprintf("SIDECAR_HOST=%s", m.host),
		fmt.Sprintf("SIDECAR_PORT=%d", m.port),
		fmt.Sprintf("AICAM_INFERENCE_BACKEND=%s", normalizeBackendEnv(m.backendMode)),
		fmt.Sprintf("AICAM_CUDA_DEVICE_ID=%s", m.gpuDeviceID),
	)
	return cmd
}

// Start launches the Python sidecar and waits for it to be ready.
func (m *LifecycleManager) Start() error {
	cmd := m.buildCommand()

	// Capture stderr for logging
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("sidecar stderr pipe: %w", err)
	}
	var stderrBuf bytes.Buffer
	go io.Copy(&stderrBuf, stderr)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("sidecar start: %w", err)
	}
	m.cmd = cmd

	// Wait for ready
	startupTimeout := m.startupTimeout
	if startupTimeout <= 0 {
		startupTimeout = 30 * time.Second
	}
	if err := m.client.WaitReady(startupTimeout); err != nil {
		stderrSummary := strings.TrimSpace(stderrBuf.String())
		m.Stop()
		if stderrSummary != "" {
			return fmt.Errorf("sidecar startup: %w; stderr: %s", err, truncate(stderrSummary, 4096))
		}
		return fmt.Errorf("sidecar startup: %w", err)
	}
	return nil
}

// Stop terminates the sidecar process gracefully.
func (m *LifecycleManager) Stop() {
	if m.cmd != nil && m.cmd.Process != nil {
		m.cmd.Process.Kill()
		m.cmd.Wait()
	}
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "..."
}
