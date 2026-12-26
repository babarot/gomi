// Package config provides configuration management for the application.
// It handles loading, validation, and access to application settings.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/go-playground/validator/v10"
	"gopkg.in/yaml.v2"

	"github.com/babarot/gomi/internal/utils/shell"
)

// Config represents the root configuration structure that holds all application settings.
type Config struct {
	Core    Core    `yaml:"core"`
	UI      UI      `yaml:"ui"`
	History History `yaml:"history"`
	Logging Logging `yaml:"logging"`
}

// Core contains core application settings that affect fundamental behaviors.
type Core struct {
	// Trash contains trash management configuration
	Trash TrashConfig `yaml:"trash"`

	// Restore contains restore-specific settings
	Restore RestoreConfig `yaml:"restore"`

	// PermanentDelete contains permanent deletion feature settings
	PermanentDelete PermanentDeleteConfig `yaml:"permanent_delete"`

	// Deprecated
	TrashDir string `yaml:"trash_dir" validate:"deprecated"`
}

// TrashConfig holds trash-specific settings for managing deleted files
type TrashConfig struct {
	// Strategy determines which trash implementation to use:
	// - "auto": automatically detect and use both XDG and legacy if available
	// - "xdg": strictly follow XDG trash specification
	// - "legacy": use gomi's legacy trash format
	Strategy string `yaml:"strategy" validate:"validStrategy|allowEmpty"`

	// HomeFallback enables fallback to home trash when external trash fails
	HomeFallback bool `yaml:"home_fallback"`

	// GomiDir specifies the trash directory for legacy mode
	GomiDir string `yaml:"gomi_dir" validate:"omitempty,validDirPath"`

	// List of forbidden paths that cannot be moved to trash
	ForbiddenPaths []ForbiddenPath `yaml:"forbidden_paths"`
}

// ForbiddenPath specifies a path that cannot be moved to trash.
// By default, a path protects itself and everything inside it. Setting
// recursive to false protects the path itself but not its contents. "/"
// protects only itself either way.
type ForbiddenPath struct {
	Path      string `yaml:"path"`
	Recursive bool   `yaml:"recursive"`
}

// UnmarshalYAML implements yaml.Unmarshaler to support:
// - scalar string: "/etc" (recursive: true)
// - mapping with path and recursive: {path: "$HOME/.config", recursive: false}
//
// recursive defaults to true when left out. Keys other than path and
// recursive are an error, so that a typo does not silently change what is
// protected.
func (f *ForbiddenPath) UnmarshalYAML(unmarshal func(any) error) error {
	var s string
	if err := unmarshal(&s); err == nil {
		f.Path = s
		f.Recursive = true
		return nil
	}

	var raw struct {
		Path      string         `yaml:"path"`
		Recursive *bool          `yaml:"recursive"`
		Unknown   map[string]any `yaml:",inline"`
	}
	if err := unmarshal(&raw); err != nil {
		return err
	}
	if len(raw.Unknown) > 0 {
		keys := slices.Sorted(maps.Keys(raw.Unknown))
		return fmt.Errorf("forbidden path: unknown key %q (want path and recursive)", keys[0])
	}
	if raw.Path == "" {
		return errors.New("forbidden path cannot be empty")
	}
	f.Path = raw.Path
	f.Recursive = raw.Recursive == nil || *raw.Recursive
	return nil
}

// MarshalYAML implements yaml.Marshaler.
func (f ForbiddenPath) MarshalYAML() (any, error) {
	if f.Recursive {
		return f.Path, nil
	}
	return struct {
		Path      string `yaml:"path"`
		Recursive bool   `yaml:"recursive"`
	}{
		Path:      f.Path,
		Recursive: f.Recursive,
	}, nil
}

// RestoreConfig defines settings for file restoration behavior
type RestoreConfig struct {
	// Confirm asks for confirmation before restoring
	Confirm bool `yaml:"confirm"`

	// Verbose enables detailed output during restore
	Verbose bool `yaml:"verbose"`
}

// PermanentDeleteConfig defines settings for file permanent deletion behavior
type PermanentDeleteConfig struct {
	Enable bool `yaml:"enable"`
}

type Logging struct {
	Enabled  bool           `yaml:"enabled"`
	Level    string         `yaml:"level" validate:"omitempty,oneof=debug info warn error"`
	Rotation RotationConfig `yaml:"rotation"`
}

type RotationConfig struct {
	MaxSize  string `yaml:"max_size" validate:"omitempty,validSize"`
	MaxFiles int    `yaml:"max_files" validate:"omitempty,gte=0"`
}

// UI holds all user interface related configurations
type UI struct {
	// Density is not used; it is read so that configs that have it load
	Density string `yaml:"density" validate:"omitempty,oneof=compact spacious"`

	// Height is how many rows the UI takes under the prompt: "auto" for
	// the rows below the prompt, a number of rows ("30") or a share of the
	// terminal ("40%"); empty is DefaultHeight
	Height string `yaml:"height" validate:"validHeight|allowEmpty"`

	// View is the view the list starts in: "group", "batches" or "picker";
	// empty is the first of Views. "recent" and "places", the names before
	// group, are read as group (places by where files came from).
	View string `yaml:"view" validate:"omitempty,oneof=group batches picker recent places"`

	// Views are the views v goes through, in order; empty is all of them.
	// "recent" and "places" are read as group.
	Views []string `yaml:"views" validate:"omitempty,dive,oneof=group batches picker recent places"`

	// Scope is what the list starts with: "here" for the files deleted
	// where gomi was started and under it, "all" for every file, or
	// "auto" for here when anything was deleted there, else all; empty is
	// "auto"
	Scope string `yaml:"scope" validate:"omitempty,oneof=auto here all"`

	// Theme names the colors the UI is drawn with; empty is "gomi"
	Theme string `yaml:"theme" validate:"validTheme|allowEmpty"`

	// Style sets a few colors of the "gomi" theme; other themes ignore it.
	// It is deprecated in favor of Theme: it is read so that configs that
	// have it keep their colors, but it is no longer documented or written
	// to a new config file
	Style StyleConfig `yaml:"style,omitempty"`

	// ExitMessage is displayed when the application exits
	ExitMessage string `yaml:"exit_message"`

	// Preview configures file preview behavior
	Preview PreviewConfig `yaml:"preview"`

	// Paginator is not used; it is read so that configs that have it load
	Paginator string `yaml:"paginator_type" validate:"omitempty,oneof=dots arabic"`
}

// StyleConfig defines the visual styling of the UI
type StyleConfig struct {
	ListView       ListViewConfig   `yaml:"list_view"`
	DetailView     DetailViewConfig `yaml:"detail_view"`
	DeletionDialog string           `yaml:"deletion_dialog" validate:"validColorCode|allowEmpty"`
}

// ListViewConfig configures the file list view
type ListViewConfig struct {
	IndentOnSelect bool   `yaml:"indent_on_select"` // not used
	Cursor         string `yaml:"cursor" validate:"validColorCode|allowEmpty"`
	Selected       string `yaml:"selected" validate:"validColorCode|allowEmpty"`
	FilterMatch    string `yaml:"filter_match" validate:"validColorCode|allowEmpty"`
	FilterPrompt   string `yaml:"filter_prompt" validate:"validColorCode|allowEmpty"`
}

// DetailViewConfig configures the detailed file view
type DetailViewConfig struct {
	Border      string            `yaml:"border" validate:"validColorCode|allowEmpty"`
	InfoPane    InfoPaneConfig    `yaml:"info_pane"` // not used
	PreviewPane PreviewPaneConfig `yaml:"preview_pane"`
}

// InfoPaneConfig configures the information panel styles
type InfoPaneConfig struct {
	DeletedFrom ColorConfig `yaml:"deleted_from"`
	DeletedAt   ColorConfig `yaml:"deleted_at"`
}

// PreviewPaneConfig configures the file preview panel
type PreviewPaneConfig struct {
	Border string      `yaml:"border" validate:"validColorCode|allowEmpty"`
	Size   ColorConfig `yaml:"size"`   // not used
	Scroll ColorConfig `yaml:"scroll"` // not used
}

// ColorConfig defines foreground and background colors
type ColorConfig struct {
	Foreground string `yaml:"fg" validate:"validColorCode|allowEmpty"`
	Background string `yaml:"bg" validate:"validColorCode|allowEmpty"`
}

// PreviewConfig configures file preview behavior
type PreviewConfig struct {
	// SyntaxHighlight enables syntax highlighting in preview
	SyntaxHighlight bool `yaml:"syntax_highlight"`

	// Colorscheme is the chroma style the preview of the "gomi" theme is
	// highlighted with; empty is "nord", or "catppuccin-latte" on a light
	// background, and other themes highlight with their own. Deprecated like Style: it is read, but no longer
	// documented or written to a new config file
	Colorscheme string `yaml:"colorscheme,omitempty"`

	// DirectoryCommand is the command used to list directory contents
	DirectoryCommand string `yaml:"directory_command"`

	// Position is where the list shows the preview of the file on the
	// cursor: "auto" (right of the list when the terminal is wide enough,
	// else nowhere), "right", "below" or "none"; empty is "auto"
	Position string `yaml:"position" validate:"omitempty,oneof=auto right below none"`

	// Image is how the preview draws images: "auto" (with the kitty
	// graphics protocol when the terminal answers for it, else with half
	// blocks), "kitty" or "halfblocks"; empty is "auto"
	Image string `yaml:"image" validate:"omitempty,oneof=auto kitty halfblocks"`
}

// History configures history management and filtering
type History struct {
	Include IncludeConfig `yaml:"include"`
	Exclude ExcludeConfig `yaml:"exclude"`
}

// IncludeConfig specifies which files to include in history
type IncludeConfig struct {
	// Period specifies how many days of history to include
	Period int `yaml:"within_days"`
}

// ExcludeConfig specifies which files to exclude from history
type ExcludeConfig struct {
	// Files lists specific filenames to exclude
	Files []string `yaml:"files"`

	// Patterns lists regex patterns to exclude
	Patterns []string `yaml:"patterns"`

	// Globs lists glob patterns to exclude
	Globs []string `yaml:"globs"`

	// Size specifies size-based exclusions
	Size SizeConfig `yaml:"size"`
}

// SizeConfig specifies size-based filtering
type SizeConfig struct {
	// Min is the minimum file size (e.g., "10MB")
	Min string `yaml:"min" validate:"validSize|allowEmpty"`

	// Max is the maximum file size (e.g., "1GB")
	Max string `yaml:"max" validate:"validSize|allowEmpty"`
}

// Load loads the configuration from the specified path.
// If path is empty, it uses the default configuration path.
func Load(path string) (*Config, error) {
	if path == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return nil, fmt.Errorf("failed to get default config path: %w", err)
		}
	}
	slog.Debug("config path found", "config-path", path)

	// Ensure config file exists
	cfg, err := ensureConfig(path)
	if err != nil {
		return nil, err
	}

	// Load and parse config
	if err := cfg.load(path); err != nil {
		return nil, err
	}

	// Validate config
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	// Expand paths and environment variables
	if err := cfg.expandPaths(); err != nil {
		return nil, err
	}

	slog.Debug("config successfully loaded")
	return cfg, nil
}

// DefaultConfigPath returns the default configuration file path following XDG spec
func DefaultConfigPath() (string, error) {
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home directory: %w", err)
		}
		configDir = filepath.Join(home, ".config")
	} else {
		slog.Debug("config follows XDG", "XDG_CONFIG_HOME", configDir)
	}
	return filepath.Join(configDir, "gomi", "config.yaml"), nil
}

// load reads and parses the configuration file
func (c *Config) load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	if err := yaml.Unmarshal(data, c); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	slog.Debug("config unmarshaled into struct")
	return nil
}

// ensureConfig ensures the config file exists, creating it with defaults
// if missing, and returns the defaults for the file to be read onto, so
// that a key left out of the file keeps its default
func ensureConfig(path string) (*Config, error) {
	// Check if file exists
	if _, err := os.Stat(path); err == nil {
		return NewDefaultConfig(), nil
	}

	// Create config directory if needed
	configDir := filepath.Dir(path)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create config directory: %w", err)
	}

	// Create default config
	cfg := NewDefaultConfig()

	// Write default config
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal default config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return nil, fmt.Errorf("failed to write default config: %w", err)
	}

	slog.Debug("ensure config")
	return cfg, nil
}

// validate performs configuration validation
func (c *Config) validate() error {
	validate := validator.New()

	validate.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name, _, _ := strings.Cut(fld.Tag.Get("yaml"), ",")
		if name == "-" {
			return ""
		}
		return name
	})

	// Register custom validators
	_ = validate.RegisterValidation("validStrategy", validateStrategy)
	_ = validate.RegisterValidation("allowEmpty", validateAllowEmpty)
	_ = validate.RegisterValidation("validSize", validateSize)
	_ = validate.RegisterValidation("validColorCode", validateColorCode)
	_ = validate.RegisterValidation("validTheme", validateTheme)
	_ = validate.RegisterValidation("validHeight", validateHeight)
	_ = validate.RegisterValidation("deprecated", validateDeprecated)
	_ = validate.RegisterValidation("validDirPath", validateDirPath)

	if err := validate.Struct(c); err != nil {
		if validationErrors, ok := errors.AsType[validator.ValidationErrors](err); ok {
			for _, err := range validationErrors {
				return fmt.Errorf("validation error: Field %s, %q is invalid", err.Field(), err.Value())
			}
		}
		return fmt.Errorf("unexpected validation error: %w", err)
	}

	// An empty entry ("", or a null such as "- ~" that yaml leaves as the
	// zero value) protects nothing, while whoever wrote it meant to protect
	// something.
	for i, fp := range c.Core.Trash.ForbiddenPaths {
		if strings.TrimSpace(fp.Path) == "" {
			return fmt.Errorf("validation error: core.trash.forbidden_paths[%d] is empty", i)
		}
	}

	slog.Debug("config validate done")
	return nil
}

// expandPaths expands all file paths in the configuration
func (c *Config) expandPaths() error {
	// Expand GomiDir path
	if c.Core.Trash.GomiDir != "" {
		expanded, err := shell.ExpandHome(c.Core.Trash.GomiDir)
		if err != nil {
			return fmt.Errorf("failed to expand GomiDir path: %w", err)
		}
		c.Core.Trash.GomiDir = expanded
	}

	return nil
}
