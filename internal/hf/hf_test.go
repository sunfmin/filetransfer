package hf

import "testing"

func TestFilter(t *testing.T) {
	files := []File{
		{Path: "config.json"},
		{Path: "text_encoder/config.json"},
		{Path: "text_encoder/model-00001.safetensors"},
		{Path: "transformer/model.safetensors"},
		{Path: "vae/diffusion_pytorch_model.safetensors"},
	}
	tests := []struct {
		name    string
		include []string
		exclude []string
		want    []string
	}{
		{"no filters keeps all", nil, nil, []string{
			"config.json", "text_encoder/config.json", "text_encoder/model-00001.safetensors",
			"transformer/model.safetensors", "vae/diffusion_pytorch_model.safetensors",
		}},
		{"include subfolder glob", []string{"text_encoder/*"}, nil,
			[]string{"text_encoder/config.json", "text_encoder/model-00001.safetensors"}},
		{"include multiple", []string{"vae/*", "*.json"}, nil,
			[]string{"config.json", "text_encoder/config.json", "vae/diffusion_pytorch_model.safetensors"}},
		{"exclude wins over include", []string{"text_encoder/*"}, []string{"*.safetensors"},
			[]string{"text_encoder/config.json"}},
		{"exclude a subfolder", nil, []string{"transformer/*"}, []string{
			"config.json", "text_encoder/config.json", "text_encoder/model-00001.safetensors",
			"vae/diffusion_pytorch_model.safetensors",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Filter(files, tt.include, tt.exclude)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d files %v, want %d %v", len(got), paths(got), len(tt.want), tt.want)
			}
			for i, f := range got {
				if f.Path != tt.want[i] {
					t.Errorf("file[%d] = %q, want %q", i, f.Path, tt.want[i])
				}
			}
		})
	}
}

func paths(fs []File) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Path
	}
	return out
}

func TestResolveURL(t *testing.T) {
	tests := []struct {
		repoType, repo, rev, path, want string
	}{
		{"model", "lllyasviel/FramePackI2V_HY", "main", "config.json",
			"https://huggingface.co/lllyasviel/FramePackI2V_HY/resolve/main/config.json"},
		{"dataset", "org/ds", "main", "data/train.parquet",
			"https://huggingface.co/datasets/org/ds/resolve/main/data/train.parquet"},
		{"model", "gpt2", "", "vocab.json",
			"https://huggingface.co/gpt2/resolve/main/vocab.json"},
	}
	for _, tt := range tests {
		if got := ResolveURL(tt.repoType, tt.repo, tt.rev, tt.path); got != tt.want {
			t.Errorf("ResolveURL(%q,%q,%q,%q)\n got: %s\nwant: %s", tt.repoType, tt.repo, tt.rev, tt.path, got, tt.want)
		}
	}
}
