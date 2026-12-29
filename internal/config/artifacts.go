package config

import "path/filepath"

// ModelPath returns where a config's main model file lives, honoring
// model.download.model_dir.
func ModelPath(cfg *Config) (string, error) { return resolveModelPath(cfg) }

// ArtifactPaths returns every model file the config loads: the main model, the
// draft and vision files, and stable-diffusion's auxiliary models. It rewrites
// hf:// references in cfg, so pass a copy that is not needed afterwards.
func ArtifactPaths(cfg *Config) ([]string, error) {
	model, err := resolveModelPath(cfg)
	if err != nil {
		return nil, err
	}
	draft, err := resolveDraftPath(cfg)
	if err != nil {
		return nil, err
	}
	mmproj, err := resolveMMProjPath(cfg)
	if err != nil {
		return nil, err
	}
	paths := []string{model, draft, mmproj}
	for _, d := range resolveSDAux(cfg) {
		paths = append(paths, d.DestPath)
	}
	if cfg.Backend == "sd" {
		sd := cfg.SD
		paths = append(paths, sd.VAE, sd.AudioVAE, sd.TAESD, sd.ClipL, sd.ClipG, sd.ClipVision, sd.T5XXL,
			sd.LLM, sd.LLMVision, sd.DiffusionModel, sd.HighNoiseDiffusionModel, sd.ControlNet, sd.UpscaleModel)
	}
	var out []string
	seen := map[string]bool{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if p = filepath.Clean(p); !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}
