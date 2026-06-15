package engine

// Engine defines the inference engine interface.
type Engine interface {
	DetectPersons(frame []byte) ([]PersonDetection, error)
	DetectFaces(frame []byte, regions []PersonDetection) ([]FaceDetection, error)
	RecognizeFace(face []byte) ([]float32, error)
	EstimatePose(frame []byte, regions []PersonDetection) ([]PoseResult, error)
	SupportsGPU() bool
	GPUMemoryUsed() float64
	Close() error
}

type PersonDetection struct {
	BBox       [4]float64 `json:"bbox"`
	Confidence float64    `json:"confidence"`
}

type FaceDetection struct {
	BBox       [4]float64 `json:"bbox"`
	Keypoints  [5][2]float64 `json:"keypoints"`
	Confidence float64    `json:"confidence"`
}

type PoseResult struct {
	Keypoints  [17][3]float64 `json:"keypoints"`
	Confidence float64        `json:"confidence"`
}

// MockEngine is a no-op implementation for development/testing.
type MockEngine struct {
	gpuAvailable bool
}

func NewMockEngine(gpuAvailable bool) *MockEngine {
	return &MockEngine{gpuAvailable: gpuAvailable}
}

func (m *MockEngine) DetectPersons(frame []byte) ([]PersonDetection, error) {
	return nil, nil
}

func (m *MockEngine) DetectFaces(frame []byte, regions []PersonDetection) ([]FaceDetection, error) {
	return nil, nil
}

func (m *MockEngine) RecognizeFace(face []byte) ([]float32, error) {
	return make([]float32, 512), nil
}

func (m *MockEngine) EstimatePose(frame []byte, regions []PersonDetection) ([]PoseResult, error) {
	return nil, nil
}

func (m *MockEngine) SupportsGPU() bool {
	return m.gpuAvailable
}

func (m *MockEngine) GPUMemoryUsed() float64 {
	return 0
}

func (m *MockEngine) Close() error {
	return nil
}


// SidecarEngine implements the Engine interface by delegating to the Python sidecar.
type SidecarEngine struct {
	client interface {
		Detect(jpegData []byte) (*struct {
			Persons []struct {
				BBox       [4]float64 `json:"bbox"`
				Confidence float64    `json:"confidence"`
			} `json:"persons"`
			Faces []struct {
				BBox       [4]float64   `json:"bbox"`
				Keypoints  [5][2]float64 `json:"keypoints"`
				Confidence float64       `json:"confidence"`
			} `json:"faces"`
			Poses []struct {
				Keypoints  [17][3]float64 `json:"keypoints"`
				Confidence float64        `json:"confidence"`
			} `json:"poses"`
		}, error)
		Recognize(faceJPEG []byte) (*struct {
			Embedding []float32 `json:"embedding"`
		}, error)
	}
	gpuAvailable bool
}

func NewSidecarEngine(client interface {
	Detect(jpegData []byte) (*struct {
		Persons []struct {
			BBox       [4]float64 `json:"bbox"`
			Confidence float64    `json:"confidence"`
		} `json:"persons"`
		Faces []struct {
			BBox       [4]float64   `json:"bbox"`
			Keypoints  [5][2]float64 `json:"keypoints"`
			Confidence float64       `json:"confidence"`
		} `json:"faces"`
		Poses []struct {
			Keypoints  [17][3]float64 `json:"keypoints"`
			Confidence float64        `json:"confidence"`
		} `json:"poses"`
	}, error)
	Recognize(faceJPEG []byte) (*struct {
		Embedding []float32 `json:"embedding"`
	}, error)
}) *SidecarEngine {
	return &SidecarEngine{client: client, gpuAvailable: true}
}

func (s *SidecarEngine) DetectPersons(frame []byte) ([]PersonDetection, error) {
	result, err := s.client.Detect(frame)
	if err != nil {
		return nil, err
	}
	dets := make([]PersonDetection, len(result.Persons))
	for i, p := range result.Persons {
		dets[i] = PersonDetection{BBox: p.BBox, Confidence: p.Confidence}
	}
	return dets, nil
}

func (s *SidecarEngine) DetectFaces(frame []byte, regions []PersonDetection) ([]FaceDetection, error) {
	result, err := s.client.Detect(frame)
	if err != nil {
		return nil, err
	}
	faces := make([]FaceDetection, len(result.Faces))
	for i, f := range result.Faces {
		faces[i] = FaceDetection{BBox: f.BBox, Keypoints: f.Keypoints, Confidence: f.Confidence}
	}
	return faces, nil
}

func (s *SidecarEngine) RecognizeFace(face []byte) ([]float32, error) {
	result, err := s.client.Recognize(face)
	if err != nil {
		return nil, err
	}
	return result.Embedding, nil
}

func (s *SidecarEngine) EstimatePose(frame []byte, regions []PersonDetection) ([]PoseResult, error) {
	result, err := s.client.Detect(frame)
	if err != nil {
		return nil, err
	}
	poses := make([]PoseResult, len(result.Poses))
	for i, p := range result.Poses {
		poses[i] = PoseResult{Keypoints: p.Keypoints, Confidence: p.Confidence}
	}
	return poses, nil
}

func (s *SidecarEngine) SupportsGPU() bool      { return s.gpuAvailable }
func (s *SidecarEngine) GPUMemoryUsed() float64  { return 0 }
func (s *SidecarEngine) Close() error            { return nil }
