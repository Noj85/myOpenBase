package migrations

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var namePattern = regexp.MustCompile(`^[0-9]{10,}_[a-z0-9_]+\.js$`)

// Item is one migration file and whether PocketBase has applied it.
type Item struct {
	Name    string `json:"name"`
	Applied bool   `json:"applied"`
	Body    string `json:"body,omitempty"`
}

func Dir(projectDir string) string {
	return filepath.Join(projectDir, "pb_migrations")
}

func DraftDir(projectDir string) string {
	return filepath.Join(projectDir, "pb_migrations_draft")
}

func List(projectDir string, applied map[string]bool) ([]Item, error) {
	live, err := namesIn(Dir(projectDir))
	if err != nil {
		return nil, err
	}
	drafts, err := namesIn(DraftDir(projectDir))
	if err != nil {
		return nil, err
	}
	seen := map[string]Item{}
	for _, name := range drafts {
		seen[name] = Item{Name: name, Applied: false}
	}
	for _, name := range live {
		seen[name] = Item{Name: name, Applied: applied[name]}
	}
	out := make([]Item, 0, len(seen))
	for _, item := range seen {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if out == nil {
		out = []Item{}
	}
	return out, nil
}

func namesIn(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() || !namePattern.MatchString(entry.Name()) {
			continue
		}
		out = append(out, entry.Name())
	}
	return out, nil
}

func Read(projectDir, name string) (string, error) {
	path, _, err := locate(projectDir, name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func Write(projectDir, name, body string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	live := filepath.Join(Dir(projectDir), name)
	path := filepath.Join(DraftDir(projectDir), name)
	if _, err := os.Stat(live); err == nil {
		path = live
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o640)
}

func Remove(projectDir, name string) error {
	path, _, err := locate(projectDir, name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// MoveToLive moves a draft into the folder PocketBase reads.
func MoveToLive(projectDir, name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	src := filepath.Join(DraftDir(projectDir), name)
	dst := filepath.Join(Dir(projectDir), name)
	if _, err := os.Stat(src); err != nil {
		if _, liveErr := os.Stat(dst); liveErr == nil {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

// MoveToDraft moves an applied file out of PocketBase's folder so a restart cannot run it again.
func MoveToDraft(projectDir, name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	src := filepath.Join(Dir(projectDir), name)
	dst := filepath.Join(DraftDir(projectDir), name)
	if _, err := os.Stat(src); err != nil {
		if _, draftErr := os.Stat(dst); draftErr == nil {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

func locate(projectDir, name string) (string, bool, error) {
	if err := ValidateName(name); err != nil {
		return "", false, err
	}
	live := filepath.Join(Dir(projectDir), name)
	if _, err := os.Stat(live); err == nil {
		return live, true, nil
	}
	draft := filepath.Join(DraftDir(projectDir), name)
	if _, err := os.Stat(draft); err == nil {
		return draft, false, nil
	}
	return "", false, fmt.Errorf("migration not found")
}

func NewName(title string) string {
	snake := strings.ToLower(title)
	var b strings.Builder
	prev := false
	for _, r := range snake {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prev = false
			continue
		}
		if !prev && b.Len() > 0 {
			b.WriteByte('_')
			prev = true
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		name = "migration"
	}
	if len(name) > 40 {
		name = name[:40]
	}
	return fmt.Sprintf("%d_%s.js", time.Now().Unix(), name)
}

func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("migration names look like 1710000000_add_posts.js")
	}
	return nil
}

func Template(kind, collection, field string) string {
	switch kind {
	case "collection":
		if collection == "" {
			collection = "posts"
		}
		return fmt.Sprintf(`/// <reference path="../pb_data/types.d.ts" />

migrate((app) => {
  const collection = new Collection({
    type: "base",
    name: %q,
    fields: [
      { type: "text", name: "title", required: true },
    ],
  })
  app.save(collection)
}, (app) => {
  const collection = app.findCollectionByNameOrId(%q)
  app.delete(collection)
})
`, collection, collection)
	case "field":
		if collection == "" {
			collection = "posts"
		}
		if field == "" {
			field = "note"
		}
		return fmt.Sprintf(`/// <reference path="../pb_data/types.d.ts" />

migrate((app) => {
  const collection = app.findCollectionByNameOrId(%q)
  collection.fields.add(new TextField({ name: %q }))
  app.save(collection)
}, (app) => {
  const collection = app.findCollectionByNameOrId(%q)
  collection.fields.removeByName(%q)
  app.save(collection)
})
`, collection, field, collection, field)
	default:
		return `/// <reference path="../pb_data/types.d.ts" />

migrate((app) => {
  app.db().newQuery(` + "`" + `
    -- Replace this with the up SQL.
    SELECT 1
  ` + "`" + `).execute()
}, (app) => {
  app.db().newQuery(` + "`" + `
    -- Replace this with the down SQL.
    SELECT 1
  ` + "`" + `).execute()
})
`
	}
}
