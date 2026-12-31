//go:build linux && cgo

package voice

import (
	"errors"
	"fmt"
	"path/filepath"

	ort "github.com/yalue/onnxruntime_go"
)

func newPlatformOrtRunner(onnxLib, wakeDir string) (ortRunner, error) {
	return newYalueRunner(onnxLib, wakeDir)
}

type yalueRunner struct {
	melSess     *ort.DynamicAdvancedSession
	embSess     *ort.DynamicAdvancedSession
	classifiers []*ort.DynamicAdvancedSession
}

func newYalueRunner(onnxLib, wakeDir string) (_ *yalueRunner, err error) {
	if !ort.IsInitialized() {
		if onnxLib != "" {
			ort.SetSharedLibraryPath(onnxLib)
		}
		if err := ort.InitializeEnvironment(); err != nil {
			return nil, fmt.Errorf("init onnxruntime: %w", err)
		}
	}
	opts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, opts.Destroy()) }()
	if err := errors.Join(opts.SetIntraOpNumThreads(1), opts.SetInterOpNumThreads(1)); err != nil {
		return nil, err
	}
	melSess, err := openOrtSession(filepath.Join(wakeDir, "melspectrogram.onnx"), opts)
	if err != nil {
		return nil, err
	}
	embSess, err := openOrtSession(filepath.Join(wakeDir, "embedding_model.onnx"), opts)
	if err != nil {
		return nil, errors.Join(err, melSess.Destroy())
	}
	var classifiers []*ort.DynamicAdvancedSession
	for _, name := range defaultWakeFiles() {
		if s, err := openOrtSession(filepath.Join(wakeDir, name), opts); err == nil {
			classifiers = append(classifiers, s)
		}
	}
	if len(classifiers) == 0 {
		return nil, errors.Join(fmt.Errorf("no wake-word ONNX models found in %s", wakeDir), melSess.Destroy(), embSess.Destroy())
	}
	return &yalueRunner{melSess: melSess, embSess: embSess, classifiers: classifiers}, nil
}

func openOrtSession(path string, opts *ort.SessionOptions) (*ort.DynamicAdvancedSession, error) {
	ins, outs, err := ort.GetInputOutputInfo(path)
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", filepath.Base(path), err)
	}
	return ort.NewDynamicAdvancedSession(path, []string{ins[0].Name}, []string{outs[0].Name}, opts)
}

func (r *yalueRunner) runFloatSession(sess *ort.DynamicAdvancedSession, shape ort.Shape, input []float32) (_ []float32, err error) {
	in, err := ort.NewTensor(shape, input)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, in.Destroy()) }()
	outputs := []ort.Value{nil}
	if err := sess.Run([]ort.Value{in}, outputs); err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, outputs[0].Destroy()) }()
	out, ok := outputs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("unexpected tensor output type %T", outputs[0])
	}
	data := out.GetData()
	cp := make([]float32, len(data))
	copy(cp, data)
	return cp, nil
}

func (r *yalueRunner) RunMel(samples []float32) ([]float32, int, error) {
	cp, err := r.runFloatSession(r.melSess, ort.NewShape(1, int64(len(samples))), samples)
	if err != nil {
		return nil, 0, err
	}
	return cp, len(cp) / melBins, nil
}

func (r *yalueRunner) RunEmbedding(windows []float32, batch int) ([]float32, error) {
	return r.runFloatSession(r.embSess, ort.NewShape(int64(batch), melWindowRows, melBins, 1), windows)
}

func (r *yalueRunner) RunClassifiers(features []float32) (float32, error) {
	var best float32
	shape := ort.NewShape(1, featWindowRows, embDim)
	for _, sess := range r.classifiers {
		data, err := r.runFloatSession(sess, shape, features)
		if err != nil {
			return 0, err
		}
		if len(data) > 0 && data[0] > best {
			best = data[0]
		}
	}
	return best, nil
}

func (r *yalueRunner) Close() error {
	errs := make([]error, 0, 2+len(r.classifiers))
	errs = append(errs, r.melSess.Destroy(), r.embSess.Destroy())
	for _, s := range r.classifiers {
		errs = append(errs, s.Destroy())
	}
	return errors.Join(errs...)
}
