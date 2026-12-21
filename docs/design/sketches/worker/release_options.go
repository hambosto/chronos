package worker

// BuildOptions identifies one build of a release.
type BuildOptions struct {
	ReleaseName string
	BuildID     string
}

// ReleaseOptions configures build-aware dispatch.
type ReleaseOptions struct {
	UseVersioning bool
	Build         BuildOptions
}

// PreferredVersionProvider picks the preferred version for a new
// version gate marker (section 7.10). Nil means no preference.
type PreferredVersionProvider func() string
