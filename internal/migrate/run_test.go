package migrate_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	"go.yaml.in/yaml/v3"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/ledger"
	"github.com/trevor-vaughan/lola-go/internal/migrate"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
	"github.com/trevor-vaughan/lola-go/internal/trash"
)

// snapshot hashes every file and link below each root, so a spec can show nothing changed.
func snapshot(roots ...string) map[string]string {
	out := map[string]string{}
	for _, root := range roots {
		r, err := os.OpenRoot(root)
		if os.IsNotExist(err) {
			continue
		}
		Expect(err).NotTo(HaveOccurred())
		Expect(fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if d.Type()&fs.ModeSymlink != 0 {
				t, err := r.Readlink(p)
				out[filepath.Join(root, p)] = "link:" + t
				return err
			}
			b, err := r.ReadFile(p)
			sum := sha256.Sum256(b)
			out[filepath.Join(root, p)] = hex.EncodeToString(sum[:])
			return err
		})).To(Succeed())
		Expect(r.Close()).To(Succeed())
	}
	return out
}

func read(p string) string {
	b, err := os.ReadFile(p)
	Expect(err).NotTo(HaveOccurred())
	return string(b)
}

// git runs git in dir with the spec's isolated config.
func git(dir string, args ...string) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	Expect(err).NotTo(HaveOccurred(), string(out))
}

var _ = Describe("Migrate", func() {
	var (
		tmp, userHome, proj, src string
		h                        pyHome
		e                        *engine.Engine
		ctx                      = context.Background()
	)
	BeforeEach(func() {
		var err error
		tmp, err = filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		userHome = filepath.Join(tmp, "home")
		h = pyHome{dir: filepath.Join(userHome, ".lola")}
		proj, src = filepath.Join(tmp, "proj"), filepath.Join(tmp, "src", "review")
		writeTree(src, reviewModule)
		h.source("review", map[string]string{"source": src, "type": "folder"})
		installAssistants(tmp)
		e = newEngine()
	})
	// python writes what the Python lola's claude-code target leaves in root for review.
	python := func(root string) {
		writeTree(root, map[string]string{
			".claude/skills/review/SKILL.md":              "python skill\n",
			".claude/skills/review/ref/checks.md":         "checks\n",
			".claude/skills/review/old.md":                "a file the module no longer has\n",
			".claude/commands/ship.md":                    "python ship\n",
			".claude/commands/ship/notes.txt":             "python sidecar\n",
			".claude/agents/critic.md":                    "python critic\n",
			".claude/skills/review_review/SKILL.md":       "a skill the Python lola renamed\n",
			".mcp.json":                                   `{"mcpServers":{"lola-gh":{"command":"gh-mcp","cwd":"` + root + `/.lola/modules/review"}}}` + "\n",
			".lola/modules/review/skills/review/SKILL.md": "python copy\n",
			"CLAUDE.md": "<!-- lola:instructions:start -->\n<!-- lola:module:review:start -->\nBe kind.\n<!-- lola:module:review:end -->\n<!-- lola:instructions:end -->\n",
		})
	}
	record := func(root string) rec {
		return rec{"module": "review", "assistant": "claude-code", "project_path": root, "skills": []string{"review", "review_review"},
			"commands": []string{"ship"}, "agents": []string{"critic"}, "mcps": []string{"lola-gh"}, "has_instructions": true}
	}
	planWith := func(opts migrate.Options) *migrate.Plan {
		st, err := migrate.Load(h.dir, userHome)
		Expect(err).NotTo(HaveOccurred())
		p, err := migrate.NewPlan(ctx, e, st, opts)
		Expect(err).NotTo(HaveOccurred())
		return p
	}
	plan := func() *migrate.Plan { return planWith(migrate.Options{}) }
	run := func(opts migrate.Options) (*migrate.Result, error) {
		return migrate.Migrate(ctx, e, planWith(opts), opts)
	}
	trashOf := func(res *migrate.Result) string {
		return filepath.Join(res.Trash, res.Destinations[0].ID)
	}

	It("installs, replaces with backup, moves the rest to the trash, and moves the Python home last", func() {
		python(proj)
		h.install(record(proj))
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.DryRun).To(BeFalse())
		d := res.Destinations[0]
		Expect(d.Status).To(Equal(migrate.StatusMigrated))
		Expect(d.Installs).To(Equal([]migrate.InstallItem{{Module: "review", PythonModules: []string{"review"}, Source: src,
			Targets: []string{"claude-code"}, Status: migrate.InstallNew, ChangedUpstream: []string{}}}))

		Expect(read(filepath.Join(proj, ".claude/commands/ship.md"))).To(ContainSubstring("Ship $ARGUMENTS"))
		Expect(read(filepath.Join(proj, ".claude/skills/review/SKILL.md"))).To(ContainSubstring("Review it."))
		Expect(read(filepath.Join(proj, ".mcp.json"))).To(ContainSubstring(`"--stdio"`))
		led, err := e.Ledger(engine.Scope{Kind: target.Project, ProjectDir: proj})
		Expect(err).NotTo(HaveOccurred())
		var owned []string
		for _, a := range led.Modules["review"].Artifacts {
			owned = append(owned, a.Path+a.Key)
		}
		Expect(owned).To(ContainElements(".claude/commands/ship.md", ".claude/commands/ship/notes.txt", ".claude/agents/critic.md",
			".claude/skills/review/SKILL.md", ".mcp.json/mcpServers/lola-gh"))

		t := trashOf(res)
		Expect(read(filepath.Join(t, ".claude/commands/ship.md"))).To(Equal("python ship\n"), "replaced files are backed up first")
		Expect(read(filepath.Join(t, ".claude/skills/review/old.md"))).To(Equal("a file the module no longer has\n"))
		Expect(read(filepath.Join(t, ".mcp.json"))).To(ContainSubstring(".lola/modules/review"))
		Expect(read(filepath.Join(t, ".claude/skills/review_review/SKILL.md"))).To(Equal("a skill the Python lola renamed\n"))
		Expect(read(filepath.Join(t, ".lola/modules/review/skills/review/SKILL.md"))).To(Equal("python copy\n"))
		Expect(filepath.Join(proj, ".claude/skills/review_review")).NotTo(BeAnExistingFile(), "moved, not copied")
		Expect(filepath.Join(proj, ".claude/skills/review/old.md")).NotTo(BeAnExistingFile(), "a backed-up leftover is unlinked")
		Expect(filepath.Join(proj, ".lola/modules/review/lola.yml")).To(BeAnExistingFile(), "lola-go's copy took the place")

		Expect(d.Replaced).To(ContainElements(
			migrate.Moved{Path: filepath.Join(proj, ".claude/commands/ship.md"), Kind: migrate.KindCommand, Trash: filepath.Join(t, ".claude/commands/ship.md")},
			migrate.Moved{Path: filepath.Join(proj, ".mcp.json"), Key: "/mcpServers/lola-gh", Kind: migrate.KindMCP, Trash: filepath.Join(t, ".mcp.json")},
		))
		Expect(d.Moved).To(ConsistOf(migrate.Moved{Path: filepath.Join(proj, ".claude/skills/review_review"), Kind: migrate.KindSkill,
			Trash: filepath.Join(t, ".claude/skills/review_review")}))
		Expect(d.NotMigrated).To(ContainElement(HaveField("Path", filepath.Join(proj, "CLAUDE.md"))))
		Expect(read(filepath.Join(proj, "CLAUDE.md"))).To(ContainSubstring("Be kind."), "instructions are never edited")

		for line := range strings.SplitSeq(strings.TrimSpace(read(filepath.Join(res.Trash, "manifest.txt"))), "\n") {
			orig, to, ok := strings.Cut(line, "\t")
			Expect(ok).To(BeTrue())
			Expect(filepath.IsAbs(orig)).To(BeTrue())
			_, err := os.Lstat(to)
			Expect(err).NotTo(HaveOccurred(), "every manifest line names an existing trash path")
		}
		record, err := trash.ReadRun(res.Trash)
		Expect(err).NotTo(HaveOccurred())
		Expect(record).To(And(HaveField("Command", "lola migrate"), HaveField("Scope", "user"), HaveField("Root", "")))
		Expect(record.Credentials).To(ContainElement(filepath.Join(t, ".mcp.json")), "a settings file holding an MCP entry may hold credentials")
		Expect(record.Credentials).NotTo(ContainElement(filepath.Join(t, ".claude/commands/ship.md")))

		Expect(res.Home.Action).To(Equal(migrate.HomeMove))
		Expect(h.dir).NotTo(BeADirectory())
		Expect(filepath.Join(res.Home.Trash, "installed.yml")).To(BeAnExistingFile())

		res, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Nothing).To(BeTrue(), "a second run does nothing")
	})

	It("installs for Cursor, replaces with backup, moves the commands it does not write, and keeps the rule file", func() {
		writeTree(proj, map[string]string{
			".cursor/skills/review/SKILL.md":              "python skill\n",
			".cursor/skills/review/ref/checks.md":         "checks\n",
			".cursor/commands/ship.md":                    "python ship\n",
			".cursor/commands/ship/notes.txt":             "python sidecar\n",
			".cursor/agents/critic.md":                    "python critic\n",
			".cursor/mcp.json":                            `{"mcpServers":{"lola-gh":{"command":"gh-mcp"}}}` + "\n",
			".cursor/rules/review-instructions.mdc":       "---\nalwaysApply: true\n---\nBe kind.\n",
			".lola/modules/review/skills/review/SKILL.md": "python copy\n",
		})
		h.install(rec{"module": "review", "assistant": "cursor", "project_path": proj, "skills": []string{"review"},
			"commands": []string{"ship"}, "agents": []string{"critic"}, "mcps": []string{"lola-gh"}, "has_instructions": true})
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		d, t := res.Destinations[0], trashOf(res)
		Expect(d.Status).To(Equal(migrate.StatusMigrated))
		Expect(d.Installs).To(ConsistOf(And(HaveField("Module", "review"), HaveField("Targets", []string{"cursor"}),
			HaveField("Status", migrate.InstallNew))))

		Expect(read(filepath.Join(proj, ".cursor/skills/review/SKILL.md"))).To(ContainSubstring("Review it."))
		Expect(read(filepath.Join(proj, ".cursor/agents/critic.md"))).To(ContainSubstring("Criticize."))
		Expect(read(filepath.Join(proj, ".cursor/mcp.json"))).To(ContainSubstring(`"--stdio"`))
		Expect(read(filepath.Join(t, ".cursor/skills/review/SKILL.md"))).To(Equal("python skill\n"), "replaced files are backed up first")
		Expect(read(filepath.Join(t, ".cursor/agents/critic.md"))).To(Equal("python critic\n"))
		Expect(read(filepath.Join(t, ".cursor/mcp.json"))).To(ContainSubstring(`"gh-mcp"`))
		Expect(d.Replaced).To(ContainElements(
			migrate.Moved{Path: filepath.Join(proj, ".cursor/skills/review"), Kind: migrate.KindSkill, Trash: filepath.Join(t, ".cursor/skills/review")},
			migrate.Moved{Path: filepath.Join(proj, ".cursor/agents/critic.md"), Kind: migrate.KindAgent, Trash: filepath.Join(t, ".cursor/agents/critic.md")},
			migrate.Moved{Path: filepath.Join(proj, ".cursor/mcp.json"), Key: "/mcpServers/lola-gh", Kind: migrate.KindMCP, Trash: filepath.Join(t, ".cursor/mcp.json")},
		))
		Expect(d.Moved).To(ConsistOf(
			migrate.Moved{Path: filepath.Join(proj, ".cursor/commands/ship.md"), Kind: migrate.KindCommand, Trash: filepath.Join(t, ".cursor/commands/ship.md")},
			migrate.Moved{Path: filepath.Join(proj, ".cursor/commands/ship"), Kind: migrate.KindCommand, Trash: filepath.Join(t, ".cursor/commands/ship")},
		), "Cursor commands are no place lola writes")
		Expect(filepath.Join(proj, ".cursor/commands/ship.md")).NotTo(BeAnExistingFile())
		Expect(d.NotMigrated).To(ContainElement(And(HaveField("What", migrate.ItemInstructions),
			HaveField("Path", filepath.Join(proj, ".cursor/rules/review-instructions.mdc")))))
		Expect(read(filepath.Join(proj, ".cursor/rules/review-instructions.mdc"))).To(ContainSubstring("Be kind."), "instructions are never edited")
		Expect(res.Home.Action).To(Equal(migrate.HomeMove))

		res, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Nothing).To(BeTrue(), "a second run does nothing")
	})

	It("installs for both Copilots, replaces with backup, moves the prompt sidecar, and leaves VS Code's MCP entries and the instruction block", func() {
		writeTree(proj, map[string]string{
			".github/skills/review/SKILL.md":              "python skill\n",
			".github/prompts/ship.prompt.md":              "python ship\n",
			".github/prompts/ship.prompt/notes.txt":       "python sidecar\n",
			".github/agents/critic.agent.md":              "python critic\n",
			".vscode/mcp.json":                            `{"mcpServers":{"lola-gh":{"command":"gh-mcp"}},"servers":{"lola-gh":{"command":"gh-mcp","type":"stdio"}}}` + "\n",
			".github/copilot-instructions.md":             "<!-- lola:instructions:start -->\n<!-- lola:module:review:start -->\nBe kind.\n<!-- lola:module:review:end -->\n<!-- lola:instructions:end -->\n",
			".lola/modules/review/skills/review/SKILL.md": "python copy\n",
		})
		copilot := func(assistant string) rec {
			return rec{"module": "review", "assistant": assistant, "project_path": proj, "skills": []string{"review"},
				"commands": []string{"ship"}, "agents": []string{"critic"}, "mcps": []string{"lola-gh"}, "has_instructions": true}
		}
		h.install(copilot("copilot-cli"), copilot("copilot-vscode"))
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		d, t := res.Destinations[0], trashOf(res)
		Expect(d.Status).To(Equal(migrate.StatusMigrated))
		Expect(d.Installs).To(ConsistOf(And(HaveField("Module", "review"), HaveField("PythonModules", []string{"review"}),
			HaveField("Targets", []string{"copilot"}), HaveField("Status", migrate.InstallNew))))

		Expect(read(filepath.Join(proj, ".github/skills/review/SKILL.md"))).To(ContainSubstring("Review it."))
		Expect(read(filepath.Join(proj, ".github/prompts/ship.prompt.md"))).To(ContainSubstring("Ship $ARGUMENTS"))
		Expect(read(filepath.Join(proj, ".github/agents/critic.agent.md"))).To(ContainSubstring("Criticize."))
		Expect(read(filepath.Join(proj, ".mcp.json"))).To(ContainSubstring(`"--stdio"`))
		Expect(read(filepath.Join(t, ".github/prompts/ship.prompt.md"))).To(Equal("python ship\n"), "replaced files are backed up first")
		Expect(d.Replaced).To(ContainElements(
			migrate.Moved{Path: filepath.Join(proj, ".github/skills/review"), Kind: migrate.KindSkill, Trash: filepath.Join(t, ".github/skills/review")},
			migrate.Moved{Path: filepath.Join(proj, ".github/prompts/ship.prompt.md"), Kind: migrate.KindCommand, Trash: filepath.Join(t, ".github/prompts/ship.prompt.md")},
			migrate.Moved{Path: filepath.Join(proj, ".github/agents/critic.agent.md"), Kind: migrate.KindAgent, Trash: filepath.Join(t, ".github/agents/critic.agent.md")},
		))
		Expect(d.Moved).To(ConsistOf(migrate.Moved{Path: filepath.Join(proj, ".github/prompts/ship.prompt"), Kind: migrate.KindCommand,
			Trash: filepath.Join(t, ".github/prompts/ship.prompt")}), "lola drops a prompt's sidecar")
		Expect(read(filepath.Join(proj, ".vscode/mcp.json"))).To(ContainSubstring(`"servers"`), "lola never edits .vscode/mcp.json")
		Expect(d.NotMigrated).To(ContainElement(And(HaveField("What", migrate.ItemInstructions),
			HaveField("Path", filepath.Join(proj, ".github/copilot-instructions.md")))))
		Expect(read(filepath.Join(proj, ".github/copilot-instructions.md"))).To(ContainSubstring("Be kind."), "instructions are never edited")

		res, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Nothing).To(BeTrue(), "a second run does nothing")
	})

	Describe("the hint for a Copilot MCP entry left in .vscode/mcp.json", func() {
		BeforeEach(func() {
			Expect(os.MkdirAll(filepath.Join(proj, ".github", "agents"), 0o755)).To(Succeed()) // Copilot is set up here
			writeFile(filepath.Join(proj, ".vscode/mcp.json"), `{"mcpServers":{"lola-gh":{"command":"gh-mcp"}},"servers":{"lola-gh":{"command":"gh-mcp","type":"stdio"}}}`+"\n")
			h.install(rec{"module": "review", "assistant": "copilot-cli", "project_path": proj, "mcps": []string{"lola-gh"}},
				rec{"module": "review", "assistant": "copilot-vscode", "project_path": proj, "mcps": []string{"lola-gh"}})
		})
		left := func(res *migrate.Result) []migrate.Item {
			var out []migrate.Item
			for _, it := range res.Destinations[0].NotMigrated {
				if it.What == migrate.ItemMCP {
					out = append(out, it)
				}
			}
			return out
		}
		item := func(key, hint string) migrate.Item {
			return migrate.Item{What: migrate.ItemMCP, Module: "review", Path: filepath.Join(proj, ".vscode/mcp.json"), Marker: key, Hints: []string{hint}}
		}

		It("lists both entries, saying lola wrote the server to .mcp.json when the run did", func() {
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			hint := "lola wrote the server to .mcp.json, which Copilot reads; remove the old entry from .vscode/mcp.json"
			Expect(left(res)).To(ConsistOf(item("/mcpServers/lola-gh", hint), item("/servers/lola-gh", hint)))
			Expect(read(filepath.Join(proj, ".mcp.json"))).To(ContainSubstring("lola-gh"))
		})

		It("does not on a dry run, which writes nothing", func() {
			res, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
			Expect(err).NotTo(HaveOccurred())
			generic := "it keeps working; remove the entry by hand when you no longer need it"
			Expect(left(res)).To(ConsistOf(item("/mcpServers/lola-gh", generic), item("/servers/lola-gh", generic)))
		})
	})

	It("writes nothing on a dry run, and shows what it would replace and move", func() {
		python(proj)
		h.install(record(proj))
		before := snapshot(proj, h.dir, filepath.Join(tmp, "state"))
		res, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.DryRun).To(BeTrue())
		Expect(res.Trash).To(BeEmpty())
		d := res.Destinations[0]
		Expect(d.Status).To(Equal(migrate.StatusPlanned))
		Expect(d.Installs[0].Module).To(Equal("review"))
		Expect(d.Replaced).To(ContainElement(migrate.Moved{Path: filepath.Join(proj, ".claude/commands/ship.md"), Kind: migrate.KindCommand}))
		Expect(d.Moved).To(ConsistOf(migrate.Moved{Path: filepath.Join(proj, ".claude/skills/review_review"), Kind: migrate.KindSkill}))
		Expect(res.Home.Action).To(Equal(migrate.HomeMove))
		Expect(snapshot(proj, h.dir, filepath.Join(tmp, "state"))).To(Equal(before))
	})

	It("writes what it imports to the base while a profile of yours is on, in its preview as in its install", func() {
		python(proj)
		h.install(record(proj))
		me := filepath.Join(e.Paths.UserProfiles, "me.yml")
		writeTree(e.Paths.UserProfiles, map[string]string{"me.yml": "version: 1\ntargets: [claude-code]\n"})
		sc := engine.Scope{Kind: target.Project, ProjectDir: proj}
		led, err := e.Ledger(sc)
		Expect(err).NotTo(HaveOccurred())
		led.Profile = &ledger.Active{Name: "user:me", By: ledger.ByOn}
		Expect(led.Save(filepath.Join(proj, ".lola", "lock.json"))).To(Succeed())

		preview, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		Expect(preview.Destinations[0].Installs).To(ConsistOf(HaveField("Module", "review")))
		_, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(read(filepath.Join(proj, ".lola", "project.yml"))).To(ContainSubstring("name: review"))
		Expect(read(me)).To(Equal("version: 1\ntargets: [claude-code]\n"), "the profile on is not written")
		led, err = e.Ledger(sc)
		Expect(err).NotTo(HaveOccurred())
		Expect(led.Modules["review"].From).To(Equal(""), "installed from project.yml")
	})

	It("installs the version it planned, though the source changed after the preview", func() {
		python(proj)
		h.install(record(proj))
		p := plan()
		_, err := migrate.Migrate(ctx, e, p, migrate.Options{Options: engine.Options{DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		writeFile(filepath.Join(src, "commands/ship.md"), "---\ndescription: Ship it\n---\nShip something newer\n")
		_, err = migrate.Migrate(ctx, e, p, migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(read(filepath.Join(proj, ".claude/commands/ship.md"))).To(ContainSubstring("Ship $ARGUMENTS"))
	})

	It("adds an assistant to a module lola-go has here at the version installed there, never upgrading it", func() {
		sc := engine.Scope{Kind: target.Project, ProjectDir: proj}
		_, err := e.Install(ctx, sc, proj, []engine.InstallRequest{{Arg: src}}, engine.Options{Targets: []string{"claude-code"}})
		Expect(err).NotTo(HaveOccurred())
		writeFile(filepath.Join(src, "commands/ship.md"), "---\ndescription: Ship it\n---\nShip something newer\n")
		writeTree(proj, map[string]string{".gemini/commands/ship.toml": "python toml\n"})
		h.install(rec{"module": "review", "assistant": "gemini-cli", "project_path": proj, "commands": []string{"ship"}})
		led, err := e.Ledger(sc)
		Expect(err).NotTo(HaveOccurred())
		p := plan()
		Expect(p.Destinations[0].Installs).To(HaveLen(1))
		Expect(led.Modules["review"].Digest).To(HavePrefix("sha256:"+p.Destinations[0].Installs[0].Version.ID), "the plan shows the installed version")
		res, err := migrate.Migrate(ctx, e, p, migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Destinations[0].Installs).To(ContainElement(HaveField("Status", migrate.InstallNew)))
		Expect(read(filepath.Join(proj, ".claude/commands/ship.md"))).NotTo(ContainSubstring("newer"))
		Expect(read(filepath.Join(proj, ".gemini/commands/ship.toml"))).NotTo(ContainSubstring("newer"))
		Expect(read(filepath.Join(proj, ".gemini/commands/ship.toml"))).To(ContainSubstring("Ship"))
	})

	It("install by name never trusts a pulled source: migrate refuses to rewrite a pulled entry", func() {
		sc := engine.Scope{Kind: target.Project, ProjectDir: proj}
		_, err := e.Install(ctx, sc, proj, []engine.InstallRequest{{Arg: src}}, engine.Options{Targets: []string{"claude-code"}})
		Expect(err).NotTo(HaveOccurred())
		mpath := filepath.Join(proj, ".lola", "project.yml")
		writeFile(mpath, strings.Replace(read(mpath), "  - name: review\n", "  - name: review\n    rules: false\n", 1)) // a pull
		writeTree(proj, map[string]string{".gemini/commands/ship.toml": "python toml\n"})
		h.install(rec{"module": "review", "assistant": "gemini-cli", "project_path": proj, "commands": []string{"ship"}})
		before := snapshot(proj)
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(snapshot(proj)).To(Equal(before), "nothing written")
		Expect(res.Destinations[0].Unmappable).To(ConsistOf(And(HaveField("Module", "review"),
			HaveField("Reason", "review: project.yml changed for it since you last trusted it"),
			HaveField("Hints", []string{"review and apply it: lola sync -C " + proj + " review"}))),
			"hints name the scope the user ran: migrate ran outside the project")

		GinkgoT().Chdir(proj)
		res, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Destinations[0].Unmappable).To(ConsistOf(HaveField("Hints", []string{"review and apply it: lola sync --project review"})),
			"from inside the project, no -C")
	})

	It("refuses a planned version removed from the cache since, writing nothing", func() {
		python(proj)
		h.install(record(proj))
		p := plan()
		_, err := e.Store.Remove("review")
		Expect(err).NotTo(HaveOccurred())
		before := snapshot(proj, h.dir)
		_, err = migrate.Migrate(ctx, e, p, migrate.Options{})
		Expect(err).To(MatchError(ContainSubstring("was removed from the cache since it was listed")))
		Expect(errs.Hints(err)).NotTo(BeEmpty())
		Expect(snapshot(proj, h.dir)).To(Equal(before))
	})

	It("a record mapped to another assistant replaces nothing of yours at that assistant's paths", func() {
		Expect(os.Remove(filepath.Join(tmp, "bin", "claude"))).To(Succeed())
		mine := filepath.Join(tmp, "config", "opencode", "commands", "ship.md")
		writeFile(mine, "the user's own command\n")
		h.install(rec{"module": "review", "assistant": "claude-code", "scope": "user", "commands": []string{"ship"}})
		_, err := run(migrate.Options{Targets: map[string][]string{"claude-code": {"opencode"}}})
		Expect(err).To(MatchError(ContainSubstring("commands/ship.md: exists and was not written by lola")))
		Expect(read(mine)).To(Equal("the user's own command\n"))
	})

	It("refuses a conflict outside the replaceable paths at any destination, writing nothing anywhere", func() {
		other := filepath.Join(tmp, "other")
		python(proj)
		python(other)
		writeFile(filepath.Join(other, ".claude/commands/ship.md"), "the user's own command\n")
		r := record(other)
		r["commands"] = []string{}
		h.install(record(proj), r)
		before := snapshot(proj, other, h.dir, filepath.Join(tmp, "state"))
		_, err := run(migrate.Options{Options: engine.Options{ForceRun: "lola migrate --force"}})
		Expect(err).To(MatchError(ContainSubstring("project " + other)))
		Expect(err).To(MatchError(ContainSubstring(".claude/commands/ship.md: exists and was not written by lola")))
		Expect(errs.Hints(err)).To(ContainElement("lola migrate --force"))
		Expect(snapshot(proj, other, h.dir, filepath.Join(tmp, "state"))).To(Equal(before))
	})

	It("coaches removing the module the Python lola skipped a same-named component in, writing nothing; the rerun migrates", func() {
		proj = filepath.Join(tmp, "it's proj") // the coached command quotes it for the shell
		kit := filepath.Join(tmp, "src", "kit")
		writeTree(kit, map[string]string{"skills/review/SKILL.md": "---\ndescription: Kit review\n---\nKit.\n",
			"agents/helper.md": "---\ndescription: helper\n---\nHelp.\n"})
		h.source("kit", map[string]string{"source": kit, "type": "folder"})
		python(proj)
		writeFile(filepath.Join(proj, ".claude/agents/helper.md"), "python helper\n")
		h.install(record(proj), rec{"module": "kit", "assistant": "claude-code", "project_path": proj, "agents": []string{"helper"}})
		before := snapshot(proj, h.dir)
		_, err := run(migrate.Options{})
		Expect(err).To(MatchError(ContainSubstring(`.claude/skills/review/SKILL.md: also provided by module "review" in this operation`)))
		Expect(err).To(MatchError(HavePrefix("project " + proj + ": review and kit both have skill/review for claude-code; " +
			"the Python lola installed review's and skipped kit's")))
		Expect(errs.Hints(err)).To(ContainElement("remove kit here with the Python lola first (its command: " +
			errs.ShellJoin([]string{"lola", "uninstall", "kit", "-a", "claude-code", proj}) + "), then rerun lola migrate"))
		Expect(errs.Hints(err)).NotTo(ContainElement(ContainSubstring("claude-code " + proj)))
		Expect(snapshot(proj, h.dir)).To(Equal(before))

		By("doing what the Python lola's uninstall does: dropping kit's record and the files it lists")
		h.install(record(proj))
		Expect(os.Remove(filepath.Join(proj, ".claude/agents/helper.md"))).To(Succeed())
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Destinations[0].Status).To(Equal(migrate.StatusMigrated))
	})

	It("keeps the general coaching when both records list the component two modules have", func() {
		proj = filepath.Join(tmp, "it's proj") // the coached command quotes it for the shell
		kit := filepath.Join(tmp, "src", "kit")
		writeTree(kit, map[string]string{"skills/review/SKILL.md": "---\ndescription: Kit review\n---\nKit.\n"})
		h.source("kit", map[string]string{"source": kit, "type": "folder"})
		python(proj)
		h.install(record(proj), rec{"module": "kit", "assistant": "claude-code", "project_path": proj, "skills": []string{"review"}})
		_, err := run(migrate.Options{})
		Expect(err).To(MatchError(ContainSubstring("also provided by module")))
		Expect(errs.Hints(err)).To(ContainElement(ContainSubstring("lola uninstall <module> -a <assistant> " + errs.ShellJoin([]string{proj}) + ")")))
		Expect(errs.Hints(err)).NotTo(ContainElement(ContainSubstring("<assistant> " + proj)))
	})

	It("keeps what lola-go did not replace with --keep-python, and the Python home", func() {
		python(proj)
		h.install(record(proj))
		res, err := run(migrate.Options{KeepPython: true})
		Expect(err).NotTo(HaveOccurred())
		Expect(read(filepath.Join(proj, ".claude/commands/ship.md"))).To(ContainSubstring("Ship $ARGUMENTS"))
		Expect(filepath.Join(res.Trash, res.Destinations[0].ID, ".claude/commands/ship.md")).To(BeAnExistingFile())
		Expect(filepath.Join(proj, ".claude/skills/review_review")).To(BeADirectory())
		Expect(res.Destinations[0].Kept).To(ContainElement(migrate.Kept{Path: filepath.Join(proj, ".claude/skills/review_review"),
			Reason: "--keep-python keeps what lola-go did not replace"}))
		Expect(res.Home).To(HaveField("Action", migrate.HomeKeep))
		Expect(res.Home.Reason).To(HavePrefix("--keep-python"))
		Expect(res.Home.Reason).To(ContainSubstring("lola-go sees a project at ~"))
		Expect(res.Home.Hints).To(ContainElement(HavePrefix("to install below ~ meanwhile, move the Python home aside: mv ")))
		Expect(h.dir).To(BeADirectory())
	})

	It("keeps, and lists, a replaced directory's files lola-go did not write with --keep-python", func() {
		python(proj)
		h.install(record(proj))
		res, err := run(migrate.Options{KeepPython: true})
		Expect(err).NotTo(HaveOccurred())
		Expect(read(filepath.Join(proj, ".claude/skills/review/old.md"))).To(Equal("a file the module no longer has\n"))
		Expect(res.Destinations[0].Kept).To(ContainElement(migrate.Kept{Path: filepath.Join(proj, ".claude/skills/review/old.md"),
			Reason: "--keep-python keeps what lola-go did not replace"}))
		Expect(read(filepath.Join(trashOf(res), ".claude/skills/review/old.md"))).To(Equal("a file the module no longer has\n"),
			"the directory was still backed up before the install")
	})

	It("maps the other assistants' paths: Gemini TOML commands replaced, OpenCode sidecars and legacy paths moved", func() {
		writeTree(proj, map[string]string{
			".gemini/commands/ship.toml":       "python toml\n",
			".opencode/commands/ship.md":       "python ship\n",
			".opencode/commands/ship/notes.md": "python sidecar\n",
			".opencode/command/ship.md":        "legacy\n",
			".opencode/agent/review.critic.md": "legacy prefixed\n",
		})
		h.install(rec{"module": "review", "assistant": "gemini-cli", "project_path": proj, "commands": []string{"ship"}},
			rec{"module": "review", "assistant": "opencode", "project_path": proj, "commands": []string{"ship"}, "agents": []string{"critic"}})
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		d, t := res.Destinations[0], trashOf(res)
		Expect(d.Installs[0].Targets).To(Equal([]string{"gemini-cli", "opencode"}))
		Expect(read(filepath.Join(proj, ".gemini/commands/ship.toml"))).NotTo(Equal("python toml\n"))
		Expect(read(filepath.Join(t, ".gemini/commands/ship.toml"))).To(Equal("python toml\n"))
		var moved []string
		for _, m := range d.Moved {
			moved = append(moved, m.Path)
		}
		Expect(moved).To(ConsistOf(filepath.Join(proj, ".opencode/commands/ship"), filepath.Join(proj, ".opencode/command/ship.md"),
			filepath.Join(proj, ".opencode/agent/review.critic.md")))
		Expect(read(filepath.Join(t, ".opencode/commands/ship/notes.md"))).To(Equal("python sidecar\n"))
	})

	It("moves a renamed component's path, which lola-go does not write", func() {
		writeTree(proj, map[string]string{".claude/skills/review_review/SKILL.md": "renamed by the Python lola\n"})
		h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review_review"}})
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Destinations[0].Moved).To(ConsistOf(HaveField("Path", filepath.Join(proj, ".claude/skills/review_review"))))
		Expect(filepath.Join(proj, ".claude/skills/review/SKILL.md")).To(BeAnExistingFile())
	})

	Describe("guards", func() {
		It("keeps a recorded path that is a symbolic link, or below one", func() {
			elsewhere := filepath.Join(tmp, "dotfiles")
			writeTree(elsewhere, map[string]string{"critic.md": "theirs\n", "old.md": "theirs\n"})
			Expect(os.MkdirAll(filepath.Join(proj, ".claude", "skills"), 0o755)).To(Succeed())
			Expect(os.MkdirAll(filepath.Join(proj, ".opencode"), 0o755)).To(Succeed())
			Expect(os.Symlink(elsewhere, filepath.Join(proj, ".opencode", "agent"))).To(Succeed())
			Expect(os.Symlink(filepath.Join(elsewhere, "old.md"), filepath.Join(proj, ".claude", "skills", "review_review"))).To(Succeed())
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review_review"}},
				rec{"module": "review", "assistant": "opencode", "project_path": proj, "agents": []string{"critic"}})
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].Kept).To(ConsistOf(
				migrate.Kept{Path: filepath.Join(proj, ".opencode/agent/critic.md"), Reason: "a symbolic link, or below one"},
				migrate.Kept{Path: filepath.Join(proj, ".claude/skills/review_review"), Reason: "a symbolic link, or below one"},
			))
			Expect(filepath.Join(elsewhere, "critic.md")).To(BeAnExistingFile())
		})

		It("with --force, backs up what it writes through a symbolically linked recorded directory and reports it replaced", func() {
			elsewhere := filepath.Join(tmp, "dotfiles", "review")
			writeTree(elsewhere, map[string]string{"SKILL.md": "theirs\n"})
			Expect(os.MkdirAll(filepath.Join(proj, ".claude", "skills"), 0o755)).To(Succeed())
			Expect(os.Symlink(elsewhere, filepath.Join(proj, ".claude", "skills", "review"))).To(Succeed())
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review"}})
			_, err := run(migrate.Options{})
			Expect(err).To(MatchError(ContainSubstring(".claude/skills/review/SKILL.md: exists and was not written by lola")))

			res, err := run(migrate.Options{Options: engine.Options{Force: true}})
			Expect(err).NotTo(HaveOccurred())
			d := res.Destinations[0]
			Expect(d.Kept).To(BeEmpty(), "nothing it wrote through is reported as kept")
			Expect(d.Replaced).To(ConsistOf(MatchFields(IgnoreExtras, Fields{
				"Path": Equal(filepath.Join(proj, ".claude/skills/review/SKILL.md")), "Kind": Equal(migrate.KindSkill)})))
			Expect(read(d.Replaced[0].Trash)).To(Equal("theirs\n"))
			Expect(read(filepath.Join(elsewhere, "SKILL.md"))).To(ContainSubstring("Review it."))
			Expect(filepath.Join(proj, ".claude", "skills", "review")).To(BeADirectory(), "the link stays")
		})

		DescribeTable("with --force, backs up what it writes through a symbolic link inside a replaced directory, and keeps the link",
			func(link, real, backup string) {
				writeTree(proj, map[string]string{".claude/skills/review/SKILL.md": "python skill\n", real + "/checks.md": "python checks\n"})
				Expect(os.Symlink(link, filepath.Join(proj, ".claude/skills/review/ref"))).To(Succeed())
				h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review"}})
				res, err := run(migrate.Options{Options: engine.Options{Force: true}})
				Expect(err).NotTo(HaveOccurred())
				d, t := res.Destinations[0], trashOf(res)
				Expect(d.Status).To(Equal(migrate.StatusMigrated))
				Expect(d.Replaced).To(ConsistOf(
					migrate.Moved{Path: filepath.Join(proj, ".claude/skills/review"), Kind: migrate.KindSkill, Trash: filepath.Join(t, ".claude/skills/review")},
					migrate.Moved{Path: filepath.Join(proj, ".claude/skills/review/ref/checks.md"), Kind: migrate.KindSkill, Trash: filepath.Join(t, backup)},
				))
				Expect(read(filepath.Join(t, backup))).To(Equal("python checks\n"), "the file behind the link is backed up, not just the link")
				Expect(read(filepath.Join(proj, real, "checks.md"))).To(Equal("checks\n"))
				Expect(read(filepath.Join(proj, ".claude/skills/review/ref/checks.md"))).To(Equal("checks\n"), "the link lola-go writes through stays")
			},
			Entry("a link out of the directory", filepath.Join("..", "..", "..", "shared"), "shared", "shared/checks.md"),
			Entry("a link within the directory, whose copy holds the file", "real", ".claude/skills/review/real", ".claude/skills/review/real/checks.md"),
		)

		It("with --force, copies each file it replaces once, into its own run", func() {
			writeTree(proj, map[string]string{".claude/skills/review/SKILL.md": "python skill\n", ".claude/skills/review/real/checks.md": "python checks\n",
				".claude/agents/critic.md": "my own critic\n"})
			Expect(os.Symlink("real", filepath.Join(proj, ".claude/skills/review/ref"))).To(Succeed())
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review"}})
			res, err := run(migrate.Options{Options: engine.Options{Force: true}})
			Expect(err).NotTo(HaveOccurred())
			runs, err := os.ReadDir(e.Paths.Trash)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(1))
			Expect(filepath.Join(e.Paths.Trash, runs[0].Name())).To(Equal(res.Trash))
			var originals []string
			for line := range strings.SplitSeq(strings.TrimSuffix(read(filepath.Join(res.Trash, "manifest.txt")), "\n"), "\n") {
				originals = append(originals, strings.Split(line, "\t")[0])
			}
			Expect(originals).To(ConsistOf(filepath.Join(proj, ".claude/skills/review"), filepath.Join(proj, ".claude/agents/critic.md"), h.dir),
				"the file behind the link is held by the directory's copy")
			Expect(res.Destinations[0].Replaced).To(ContainElement(migrate.Moved{Path: filepath.Join(proj, ".claude/agents/critic.md"),
				Kind: migrate.KindAgent, Trash: filepath.Join(trashOf(res), ".claude/agents/critic.md")}))
			Expect(read(filepath.Join(trashOf(res), ".claude/agents/critic.md"))).To(Equal("my own critic\n"))
		})

		DescribeTable("owns the file a link within a replaced directory leads to: it neither unlinks it nor keeps it as edited",
			func(checks string, links map[string]string, opts migrate.Options) {
				writeTree(proj, map[string]string{".claude/skills/review/real/checks.md": checks})
				for l, to := range links {
					p := filepath.Join(proj, ".claude/skills/review", filepath.FromSlash(l))
					Expect(os.MkdirAll(filepath.Dir(p), 0o755)).To(Succeed())
					if strings.HasPrefix(to, "/") {
						to = filepath.Join(tmp, to)
					}
					Expect(os.Symlink(filepath.FromSlash(to), p)).To(Succeed())
				}
				h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review"}})
				res, err := run(opts)
				Expect(err).NotTo(HaveOccurred())
				d := res.Destinations[0]
				Expect(d.Status).To(Equal(migrate.StatusMigrated))
				Expect(d.Kept).To(BeEmpty())
				Expect(read(filepath.Join(proj, ".claude/skills/review/ref/checks.md"))).To(Equal("checks\n"))
			},
			Entry("the Python copy matches what lola-go writes", "checks\n", map[string]string{"ref": "real"}, migrate.Options{}),
			Entry("with --force, the Python copy differs", "python checks\n", map[string]string{"ref": "real"},
				migrate.Options{Options: engine.Options{Force: true}}),
			Entry("with --keep-python", "checks\n", map[string]string{"ref": "real"}, migrate.Options{KeepPython: true}),
			Entry("through a chain of two links", "checks\n", map[string]string{"ref": "mid", "mid": "real"}, migrate.Options{}),
			Entry("through a file link part-way along", "checks\n", map[string]string{"ref": "x", "x/checks.md": "../real/checks.md"},
				migrate.Options{}),
			Entry("through a link out of the directory and back", "checks\n", map[string]string{"ref": "../review/real"}, migrate.Options{}),
			Entry("through an absolute link to a link outside that leads back", "checks\n",
				map[string]string{"ref": "/out", "../../../../out": "proj/.claude/skills/review/real"}, migrate.Options{}),
		)

		It("does not own a file whose path only reads as inside, when a link before .. leads out", func() {
			review := filepath.Join(proj, ".claude/skills/review")
			writeTree(tmp, map[string]string{"proj/.claude/skills/review/real/checks.md": "checks\n", "real/checks.md": "checks\n",
				"outdir/keep.md": "x\n"})
			Expect(os.Symlink(filepath.Join("..", "..", "..", "..", "outdir"), filepath.Join(review, "sub"))).To(Succeed())
			Expect(os.Symlink(strings.Join([]string{review, "sub", "..", "real"}, string(filepath.Separator)), filepath.Join(review, "ref"))).To(Succeed())
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review"}})
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].Kept).To(BeEmpty())
			Expect(read(filepath.Join(review, "ref/checks.md"))).To(Equal("checks\n"))
			Expect(filepath.Join(review, "real")).NotTo(BeAnExistingFile(), "the Python copy inside is a leftover: it matches its backup")
		})

		It("keeps what git tracks, a partly tracked directory whole, unless --force", func() {
			writeTree(proj, map[string]string{".opencode/agent/critic.md": "tracked\n", ".claude/skills/review_review/a.md": "tracked\n",
				".claude/skills/review_review/b.md": "untracked\n", ".opencode/commands/ship/notes.md": "untracked\n",
				".mcp.json": `{"mcpServers":{"lola-gh":{"command":"python"}}}`})
			git(proj, "init", "-q")
			git(proj, "add", ".opencode/agent/critic.md", ".claude/skills/review_review/a.md", ".mcp.json")
			git(proj, "commit", "-q", "-m", "x")
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review_review"},
				"mcps": []string{"lola-gh"}},
				rec{"module": "review", "assistant": "opencode", "project_path": proj, "commands": []string{"ship"}, "agents": []string{"critic"}})
			res, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].Kept).To(ConsistOf(
				migrate.Kept{Path: filepath.Join(proj, ".opencode/agent/critic.md"), Reason: "tracked by git; --force moves it anyway"},
				migrate.Kept{Path: filepath.Join(proj, ".claude/skills/review_review"), Reason: "tracked by git; --force moves it anyway"},
			))
			Expect(res.Destinations[0].Moved).To(ConsistOf(HaveField("Path", filepath.Join(proj, ".opencode/commands/ship"))))
			Expect(res.Destinations[0].Replaced).To(ConsistOf(HaveField("Path", filepath.Join(proj, ".mcp.json"))),
				"an MCP entry is edited in place like every install edits a tracked settings file")

			res, err = run(migrate.Options{Options: engine.Options{Force: true}})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].Moved).To(HaveLen(3))
		})

		It("refuses, naming why it keeps it, a tracked recorded path the install writes; --force replaces it with a backup", func() {
			writeTree(proj, map[string]string{".claude/agents/critic.md": "python critic\n"})
			git(proj, "init", "-q")
			git(proj, "add", ".claude/agents/critic.md")
			git(proj, "commit", "-q", "-m", "x")
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "agents": []string{"critic"}})
			before := snapshot(proj, h.dir, filepath.Join(tmp, "state"))
			for _, dry := range []bool{true, false} {
				_, err := run(migrate.Options{Options: engine.Options{DryRun: dry}})
				Expect(err).To(MatchError(HavePrefix("project " + proj + ": the install writes " + filepath.Join(proj, ".claude/agents/critic.md") +
					", which lola migrate keeps (tracked by git; --force moves it anyway): refusing to change anything")))
				Expect(errs.Hints(err)).To(ConsistOf("rerun lola migrate with --force, which replaces it after backing it up into the trash"))
				Expect(snapshot(proj, h.dir, filepath.Join(tmp, "state"))).To(Equal(before))
			}

			res, err := run(migrate.Options{Options: engine.Options{Force: true}})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].Replaced).To(ConsistOf(migrate.Moved{Path: filepath.Join(proj, ".claude/agents/critic.md"),
				Kind: migrate.KindAgent, Trash: filepath.Join(trashOf(res), ".claude/agents/critic.md")}))
			Expect(read(filepath.Join(trashOf(res), ".claude/agents/critic.md"))).To(Equal("python critic\n"))
			Expect(read(filepath.Join(proj, ".claude/agents/critic.md"))).To(ContainSubstring("Criticize."))
		})

		It("refuses, naming why it keeps it, a recorded path below a symbolic link that the install writes", func() {
			elsewhere := filepath.Join(tmp, "dotfiles")
			writeTree(elsewhere, map[string]string{"critic.md": "theirs\n"})
			Expect(os.MkdirAll(filepath.Join(proj, ".claude"), 0o755)).To(Succeed())
			Expect(os.Symlink(elsewhere, filepath.Join(proj, ".claude", "agents"))).To(Succeed())
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "agents": []string{"critic"}})
			before := snapshot(proj, elsewhere, h.dir, filepath.Join(tmp, "state"))
			_, err := run(migrate.Options{})
			Expect(err).To(MatchError(HavePrefix("project " + proj + ": the install writes " + filepath.Join(proj, ".claude/agents/critic.md") +
				", which lola migrate keeps (a symbolic link, or below one): refusing to change anything")))
			Expect(errs.Hints(err)).To(ConsistOf("rerun lola migrate with --force, which replaces it after backing it up into the trash",
				"or replace the symbolic link with a directory, then rerun lola migrate"))
			Expect(snapshot(proj, elsewhere, h.dir, filepath.Join(tmp, "state"))).To(Equal(before))
		})

		It("keeps a path in a git work tree when git is missing, failing closed", func() {
			writeTree(proj, map[string]string{".opencode/agent/critic.md": "x\n"})
			git(proj, "init", "-q")
			h.install(rec{"module": "review", "assistant": "opencode", "project_path": proj, "agents": []string{"critic"}})
			GinkgoT().Setenv("PATH", filepath.Join(tmp, "bin"))
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].Kept).To(ConsistOf(migrate.Kept{Path: filepath.Join(proj, ".opencode/agent/critic.md"),
				Reason: "in a git work tree, and git is not on PATH to tell whether it is tracked; --force moves it anyway"}))
		})

		It("never replaces or moves a path a lola-go module owns", func() {
			other := filepath.Join(tmp, "src", "other")
			writeTree(other, map[string]string{"skills/review_review/SKILL.md": "---\ndescription: mine\n---\nMine.\n"})
			_, err := e.Install(ctx, engine.Scope{Kind: target.Project, ProjectDir: proj}, proj, []engine.InstallRequest{{Arg: other}},
				engine.Options{Targets: []string{"claude-code"}})
			Expect(err).NotTo(HaveOccurred())
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj, "skills": []string{"review_review"}})
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].Kept).To(ConsistOf(migrate.Kept{Path: filepath.Join(proj, ".claude/skills/review_review"),
				Reason: "owned by lola-go module other"}))
			Expect(read(filepath.Join(proj, ".claude/skills/review_review/SKILL.md"))).To(ContainSubstring("Mine."))
		})
	})

	Describe("the Python home and module copies", func() {
		It("leaves every record of a module at a destination, and its copy, when one record cannot be migrated", func() {
			tools := filepath.Join(tmp, "src", "toolkit")
			writeTree(tools, map[string]string{"commands/t.md": "T\n"})
			h.source("tools", map[string]string{"source": tools, "type": "folder"})
			writeTree(proj, map[string]string{".lola/modules/tools/commands/t.md": "T\n", ".claude/commands/t.md": "python t\n"})
			h.install(rec{"module": "tools", "assistant": "claude-code", "project_path": proj, "commands": []string{"t"}},
				rec{"module": "tools", "assistant": "openclaw", "project_path": proj})
			before := snapshot(proj)
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			d := res.Destinations[0]
			Expect(d.Installs).To(BeEmpty())
			Expect(d.Unmappable).To(ConsistOf(HaveField("Assistant", "openclaw"),
				HaveField("Reason", "kept with tools for openclaw, which lola-go cannot migrate: they share the Python lola's copy of tools")))
			Expect(snapshot(proj)).To(Equal(before))
			Expect(res.Home.Action).To(Equal(migrate.HomeKeep))
			Expect(res.Home.Reason).To(HavePrefix("2 record(s) lola-go cannot migrate are still in installed.yml"))
			Expect(res.Home.Hints).To(ContainElement(ContainSubstring("fix each by its hint and rerun lola migrate")))

			res, err = run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Nothing).To(BeTrue(), "a second run only reports")
		})

		It("keeps the home and module copies an MCP entry left in place references", func() {
			writeTree(userHome, map[string]string{
				".mcp.json": `{"mcpServers":{"lola-gh":{"command":"gh-mcp","env":{"PLUGIN_DATA":"` + h.dir + `/plugin-data/review"}}}}`,
			})
			h.install(rec{"module": "review", "assistant": "claude-code", "scope": "user", "mcps": []string{"lola-gh"}})
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Destinations[0].NotMigrated).To(ContainElement(migrate.Item{What: migrate.ItemMCP, Module: "review",
				Path: filepath.Join(userHome, ".mcp.json"), Marker: "/mcpServers/lola-gh", Hints: []string{"Claude Code reads ~/.mcp.json only for sessions started in ~; lola wrote the server to ~/.claude.json, which every session reads. Remove the old entry from ~/.mcp.json"}}))
			Expect(read(filepath.Join(userHome, ".claude.json"))).To(ContainSubstring("lola-gh"), "lola-go writes its own entry")
			Expect(res.Home.Action).To(Equal(migrate.HomeKeep))
			Expect(res.Home.Reason).To(HavePrefix("referenced by MCP server lola-gh in " + filepath.Join(userHome, ".mcp.json")))
		})

		Describe("the hint for an MCP entry left in ~/.mcp.json", func() {
			generic := "it keeps working; remove the entry by hand when you no longer need it"
			BeforeEach(func() {
				writeTree(userHome, map[string]string{
					".mcp.json": `{"mcpServers":{"lola-gh":{"command":"gh-mcp","env":{"PLUGIN_DATA":"` + h.dir + `/plugin-data/review"}}}}`,
				})
				h.install(rec{"module": "review", "assistant": "claude-code", "scope": "user", "mcps": []string{"lola-gh"}})
			})
			hint := func(res *migrate.Result) string {
				Expect(res.Destinations[0].NotMigrated).To(ContainElement(HaveField("What", migrate.ItemMCP)))
				for _, it := range res.Destinations[0].NotMigrated {
					if it.What == migrate.ItemMCP {
						return strings.Join(it.Hints, "\n")
					}
				}
				return ""
			}

			It("says lola wrote the server to ~/.claude.json when the run did", func() {
				res, err := run(migrate.Options{})
				Expect(err).NotTo(HaveOccurred())
				Expect(hint(res)).To(ContainSubstring("lola wrote the server to ~/.claude.json"))
			})

			It("does not on a dry run, which writes nothing", func() {
				res, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
				Expect(err).NotTo(HaveOccurred())
				Expect(hint(res)).To(Equal(generic))
			})
		})

		It("refuses an install that would replace a module copy no record it migrates accounts for, writing nothing", func() {
			tools := filepath.Join(tmp, "src", "tools")
			writeTree(tools, map[string]string{"commands/t.md": "T\n"})
			h.source("pytools", map[string]string{"source": tools, "type": "folder"})
			writeTree(proj, map[string]string{".lola/modules/tools/notes.md": "not the Python lola's\n", ".claude/commands/t.md": "python t\n"})
			h.install(rec{"module": "pytools", "assistant": "claude-code", "project_path": proj, "commands": []string{"t"}})
			before := snapshot(proj, h.dir)
			_, err := run(migrate.Options{})
			Expect(err).To(MatchError("project " + proj + ": installing tools would replace " + filepath.Join(proj, ".lola/modules/tools") +
				", which neither lola-go nor a Python lola install lola migrate migrates here owns"))
			Expect(errs.Hints(err)).To(ConsistOf(ContainSubstring("move it out of " + filepath.Join(proj, ".lola/modules"))))
			Expect(snapshot(proj, h.dir)).To(Equal(before))
		})

		Describe("a Python module copy the install swaps out", func() {
			var tools string
			BeforeEach(func() {
				tools = filepath.Join(tmp, "src", "tools")
				writeTree(tools, map[string]string{"commands/t.md": "T\n"})
				h.source("tools", map[string]string{"source": tools, "type": "folder"})
				writeTree(proj, map[string]string{".lola/modules/tools/commands/t.md": "T\n", ".claude/commands/t.md": "python t\n"})
				git(proj, "init", "-q")
				git(proj, "add", ".lola/modules/tools/commands/t.md")
				git(proj, "commit", "-q", "-m", "x")
				h.install(rec{"module": "tools", "assistant": "claude-code", "project_path": proj, "commands": []string{"t"}})
			})

			It("refuses a git-tracked copy without --force, writing nothing", func() {
				before := snapshot(proj, h.dir, filepath.Join(tmp, "state"))
				_, err := run(migrate.Options{})
				Expect(err).To(MatchError(ContainSubstring(filepath.Join(proj, ".lola/modules/tools"))))
				Expect(err).To(MatchError(ContainSubstring("tracked by git")))
				Expect(errs.Hints(err)).To(ContainElement(ContainSubstring("--force")))
				Expect(snapshot(proj, h.dir, filepath.Join(tmp, "state"))).To(Equal(before))
			})

			It("replaces it with a backup under --force", func() {
				res, err := run(migrate.Options{Options: engine.Options{Force: true}})
				Expect(err).NotTo(HaveOccurred())
				Expect(res.Destinations[0].Status).To(Equal(migrate.StatusMigrated))
				Expect(filepath.Join(trashOf(res), ".lola/modules/tools/commands/t.md")).To(BeAnExistingFile())
			})
		})

		It("keeps only the module copy an MCP entry left in place references, not its siblings", func() {
			for _, m := range []string{"tools", "kit"} {
				src := filepath.Join(tmp, "src", m+"src")
				writeTree(src, map[string]string{"commands/" + m + ".md": m + "\n"})
				h.source(m, map[string]string{"source": src, "type": "folder"})
				writeTree(proj, map[string]string{".lola/modules/" + m + "/commands/" + m + ".md": m + "\n"})
			}
			writeTree(userHome, map[string]string{
				".mcp.json": `{"mcpServers":{"lola-gh":{"command":"` + proj + `/.lola/modules/kit/bin/gh"}}}`,
			})
			h.install(rec{"module": "review", "assistant": "claude-code", "scope": "user", "mcps": []string{"lola-gh"}},
				rec{"module": "tools", "assistant": "claude-code", "project_path": proj},
				rec{"module": "kit", "assistant": "claude-code", "project_path": proj})
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			d := res.Destinations[0]
			Expect(d.Root).To(Equal(proj))
			Expect(d.Moved).To(ConsistOf(HaveField("Path", filepath.Join(proj, ".lola/modules/tools"))))
			Expect(d.Kept).To(ConsistOf(migrate.Kept{Path: filepath.Join(proj, ".lola/modules/kit"),
				Reason: "referenced by MCP server lola-gh in " + filepath.Join(userHome, ".mcp.json")}))
		})

		DescribeTable("keeps the home unless it holds only what the Python lola writes",
			func(setup func(), want string) {
				h.install(rec{"module": "review", "assistant": "claude-code", "scope": "user"})
				setup()
				res, err := run(migrate.Options{})
				Expect(err).NotTo(HaveOccurred())
				if want == "" {
					Expect(res.Home.Action).To(Equal(migrate.HomeMove))
					return
				}
				Expect(res.Home.Action).To(Equal(migrate.HomeKeep))
				Expect(res.Home.Reason).To(HavePrefix(want))
			},
			Entry("stale temporary files are ignored", func() {
				writeFile(filepath.Join(h.dir, ".installed.yml.abc.tmp"), "")
				Expect(os.MkdirAll(filepath.Join(h.dir, "market", "x"), 0o755)).To(Succeed())
			}, ""),
			Entry("a file the Python lola does not write", func() { writeFile(filepath.Join(h.dir, "notes.txt"), "mine") },
				"it holds notes.txt, which the Python lola does not write there"),
			Entry("a home that is a symbolic link", func() {
				real := filepath.Join(tmp, "real-lola")
				Expect(os.Rename(h.dir, real)).To(Succeed())
				Expect(os.Symlink(real, h.dir)).To(Succeed())
			}, "it is a symbolic link"),
		)

		It("refuses a home that holds a destination or is lola-go's own directory", func() {
			GinkgoT().Setenv("LOLA_HOME", tmp)
			h = pyHome{dir: tmp}
			h.source("review", map[string]string{"source": src, "type": "folder"})
			Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
			h.install(rec{"module": "review", "assistant": "claude-code", "project_path": proj})
			res, err := run(migrate.Options{})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Home.Action).To(Equal(migrate.HomeKeep))
			Expect(res.Home.Reason).To(HavePrefix("it holds the project " + proj))
		})
	})

	It("asks one receipt for what --trust covers in every destination, and records it only after a yes", func() {
		hooked := filepath.Join(tmp, "src", "hooked")
		writeTree(hooked, map[string]string{"lola.yml": "name: hooked\nhooks: {pre-install: pre.sh}\n", "commands/h.md": "H\n",
			"pre.sh": "#!/bin/sh\nexit 0\n"})
		Expect(os.Chmod(filepath.Join(hooked, "pre.sh"), 0o755)).To(Succeed())
		h.source("hooked", map[string]string{"source": hooked, "type": "folder"})
		other := filepath.Join(tmp, "other")
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
		Expect(os.MkdirAll(other, 0o755)).To(Succeed())
		h.install(rec{"module": "hooked", "assistant": "claude-code", "project_path": proj},
			rec{"module": "hooked", "assistant": "claude-code", "project_path": other})
		var asked [][]engine.Consent
		receipt := func(answer bool) func([]engine.Consent) (bool, error) {
			return func(cs []engine.Consent) (bool, error) { asked = append(asked, cs); return answer, nil }
		}
		preview, err := run(migrate.Options{Options: engine.Options{Trust: engine.TrustHooks, Unseen: true, DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		want := []engine.Consent{{Kind: "hooks", Item: "hooked pre-install", Change: engine.ConsentNew}}
		Expect(preview.Trusted).To(Equal(want), "a dry run lists what --trust would cover, once")

		_, err = run(migrate.Options{Options: engine.Options{Trust: engine.TrustHooks, Unseen: true, Receipt: receipt(false)}})
		Expect(err).To(MatchError(engine.ErrDeclined))
		Expect(asked).To(Equal([][]engine.Consent{want}), "one receipt for both destinations")
		Expect(e.Paths.Consent).NotTo(BeAnExistingFile())
		Expect(filepath.Join(proj, ".claude")).NotTo(BeADirectory())

		asked = nil
		res, err := run(migrate.Options{Options: engine.Options{Trust: engine.TrustHooks, Unseen: true, Receipt: receipt(true)}})
		Expect(err).NotTo(HaveOccurred())
		Expect(asked).To(HaveLen(1))
		Expect(res.Trusted).To(Equal(want))
		Expect(e.Paths.Consent).To(BeAnExistingFile())
		Expect(filepath.Join(other, ".claude", "commands", "h.md")).To(BeAnExistingFile())
	})

	It("runs a hook a terminal said yes to before anything was written, recording the consent when it installs", func() {
		mark := filepath.Join(tmp, "hook-ran")
		hooked := filepath.Join(tmp, "src", "hooked")
		writeTree(hooked, map[string]string{"lola.yml": "name: hooked\nhooks: {pre-install: pre.sh}\n", "commands/h.md": "H\n",
			"pre.sh": "#!/bin/sh\necho ran >> '" + mark + "'\n"})
		Expect(os.Chmod(filepath.Join(hooked, "pre.sh"), 0o755)).To(Succeed())
		h.source("hooked", map[string]string{"source": hooked, "type": "folder"})
		other := filepath.Join(tmp, "other")
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
		Expect(os.MkdirAll(other, 0o755)).To(Succeed())
		h.install(rec{"module": "hooked", "assistant": "claude-code", "project_path": proj},
			rec{"module": "hooked", "assistant": "claude-code", "project_path": other})
		var asked []string
		res, err := run(migrate.Options{Options: engine.Options{Ask: func(module string, _ []engine.HookScript) (bool, error) {
			asked = append(asked, module)
			return true, nil
		}}})
		Expect(err).NotTo(HaveOccurred())
		Expect(asked).To(HaveEach("hooked"))
		Expect(res.Destinations).To(HaveEach(HaveField("Status", migrate.StatusMigrated)))
		Expect(os.ReadFile(mark)).To(Equal([]byte("ran\nran\n")), "the hook ran in each destination")
		Expect(e.Paths.Consent).To(BeAnExistingFile())
		Expect(filepath.Join(other, ".claude", "commands", "h.md")).To(BeAnExistingFile())
	})

	It("grants nothing the receipt did not show: a hook changed after it is refused", func() {
		hooked := filepath.Join(tmp, "src", "hooked")
		writeTree(hooked, map[string]string{"lola.yml": "name: hooked\nhooks: {pre-install: pre.sh}\n", "commands/h.md": "H\n",
			"pre.sh": "#!/bin/sh\nexit 0\n"})
		Expect(os.Chmod(filepath.Join(hooked, "pre.sh"), 0o755)).To(Succeed())
		h.source("hooked", map[string]string{"source": hooked, "type": "folder"})
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
		h.install(rec{"module": "hooked", "assistant": "claude-code", "project_path": proj})
		p := plan()
		// The cached hook changes after the receipt showed it, before the install runs it.
		changed := func([]engine.Consent) (bool, error) {
			scripts, err := filepath.Glob(filepath.Join(e.Paths.Store, "hooked", "versions", "*", "content", "pre.sh"))
			Expect(err).NotTo(HaveOccurred())
			Expect(scripts).To(HaveLen(1))
			Expect(os.WriteFile(scripts[0], []byte("#!/bin/sh\nexit 0\ntrue\n"), 0o755)).To(Succeed())
			return true, nil
		}
		res, err := migrate.Migrate(ctx, e, p, migrate.Options{Options: engine.Options{Trust: engine.TrustHooks, Unseen: true, Receipt: changed}})
		Expect(err).To(HaveOccurred())
		Expect(res.Destinations[0].Status).To(Equal(migrate.StatusFailed))
		Expect(res.Destinations[0].Error).To(ContainSubstring("what --trust covers changed after you answered its receipt; nothing more was written"))
	})

	It("a run that fails after a destination's grants carries what it recorded in its error", func() {
		hooked := filepath.Join(tmp, "src", "hooked")
		writeTree(hooked, map[string]string{"lola.yml": "name: hooked\nhooks: {pre-install: pre.sh}\n", "commands/h.md": "H\n",
			"pre.sh": "#!/bin/sh\nexit 3\n"})
		Expect(os.Chmod(filepath.Join(hooked, "pre.sh"), 0o755)).To(Succeed())
		h.source("hooked", map[string]string{"source": hooked, "type": "folder"})
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
		h.install(rec{"module": "hooked", "assistant": "claude-code", "project_path": proj})
		res, err := run(migrate.Options{Options: engine.Options{Trust: engine.TrustHooks, Unseen: true}})
		Expect(err).To(HaveOccurred())
		te, ok := errors.AsType[*engine.TrustedError](err)
		Expect(ok).To(BeTrue(), "%v", err)
		want := []engine.Consent{{Kind: "hooks", Item: "hooked pre-install", Change: engine.ConsentNew}}
		Expect(te.Trusted).To(Equal(want))
		Expect(res.Trusted).To(Equal(want), "trusted is what was recorded")
	})

	It("migrates the other destinations when one fails, keeps the home, and names the failure", func() {
		hooked := filepath.Join(tmp, "src", "hooked")
		writeTree(hooked, map[string]string{"lola.yml": "name: hooked\nhooks: {pre-install: pre.sh}\n", "commands/h.md": "H\n",
			"pre.sh": "#!/bin/sh\nexit 3\n"})
		Expect(os.Chmod(filepath.Join(hooked, "pre.sh"), 0o755)).To(Succeed())
		h.source("hooked", map[string]string{"source": hooked, "type": "folder"})
		other := filepath.Join(tmp, "other")
		python(proj)
		writeTree(other, map[string]string{".claude/commands/h.md": "python h\n"})
		h.install(record(proj), rec{"module": "hooked", "assistant": "claude-code", "project_path": other, "commands": []string{"h"}})
		res, err := run(migrate.Options{Options: engine.Options{Trust: engine.TrustHooks, Unseen: true}})
		Expect(err).To(MatchError(ContainSubstring("lola migrate did not finish: project " + other + " failed")))
		Expect(errs.Hints(err)).To(ContainElement(ContainSubstring("rerun lola migrate")))
		Expect(res.Destinations[0].Root).To(Equal(other))
		Expect(res.Destinations[0].Status).To(Equal(migrate.StatusFailed))
		Expect(res.Destinations[0].Error).To(ContainSubstring("pre-install"))
		Expect(read(filepath.Join(other, ".claude/commands/h.md"))).To(Equal("python h\n"))
		Expect(res.Destinations[1].Status).To(Equal(migrate.StatusMigrated))
		Expect(filepath.Join(proj, ".claude/skills/review_review")).NotTo(BeAnExistingFile())
		Expect(res.Home.Action).To(Equal(migrate.HomeKeep))
		Expect(res.Home.Reason).To(HavePrefix("a destination failed"))
		Expect(res.Summary).To(Equal(migrate.Summary{Migrated: 1, Failed: 1}), "each record once, by its destination's outcome")
	})

	It("reports what it did and coaches when the trash cannot be closed", func() {
		base := filepath.Join(tmp, "state", "lola", "trash")
		By("a hook that copies a read-only directory into the unused trash, so removing it fails")
		locked := filepath.Join(tmp, "locked", "x")
		writeFile(filepath.Join(locked, "f"), "f")
		Expect(os.Chmod(locked, 0o500)).To(Succeed())
		DeferCleanup(func() {
			copies, err := filepath.Glob(filepath.Join(base, "*", "x"))
			Expect(err).NotTo(HaveOccurred())
			for _, p := range append(copies, locked) {
				Expect(os.Chmod(p, 0o700)).To(Succeed())
			}
		})
		hooked := filepath.Join(tmp, "src", "hooked")
		writeTree(hooked, map[string]string{"lola.yml": "name: hooked\nhooks: {pre-install: pre.sh}\n", "commands/h.md": "H\n",
			"pre.sh": "#!/bin/sh\ncp -Rp '" + locked + "' '" + base + "'/*/\n"})
		Expect(os.Chmod(filepath.Join(hooked, "pre.sh"), 0o755)).To(Succeed())
		h.source("hooked", map[string]string{"source": hooked, "type": "folder"})
		writeFile(filepath.Join(h.dir, "notes.txt"), "keeps the home in place")
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
		h.install(rec{"module": "hooked", "assistant": "claude-code", "project_path": proj})
		res, err := run(migrate.Options{Options: engine.Options{Trust: engine.TrustHooks, Unseen: true}})
		Expect(err).To(MatchError(HavePrefix("lola migrate did not finish: closing the trash failed: ")))
		Expect(res).NotTo(BeNil())
		Expect(res.Destinations[0].Status).To(Equal(migrate.StatusMigrated))
		Expect(res.Trash).To(BeEmpty(), "nothing was put in it")
		hints := errs.Hints(err)
		dirs, err := filepath.Glob(filepath.Join(base, "*"))
		Expect(err).NotTo(HaveOccurred())
		Expect(dirs).To(HaveLen(1))
		Expect(hints).To(ContainElement("the trash is " + dirs[0] + "; its manifest.txt lists everything lola backed up or moved there"))
	})

	It("asks every hook consent before writing anything, so a cancelled prompt writes nothing anywhere", func() {
		hooked := filepath.Join(tmp, "src", "hooked")
		writeTree(hooked, map[string]string{"lola.yml": "name: hooked\nhooks: {pre-install: pre.sh}\n", "commands/h.md": "H\n",
			"pre.sh": "#!/bin/sh\nexit 0\n"})
		Expect(os.Chmod(filepath.Join(hooked, "pre.sh"), 0o755)).To(Succeed())
		h.source("hooked", map[string]string{"source": hooked, "type": "folder"})
		other := filepath.Join(tmp, "zz-other")
		python(proj)
		Expect(os.MkdirAll(other, 0o755)).To(Succeed())
		h.install(record(proj), rec{"module": "hooked", "assistant": "claude-code", "project_path": other})
		before := snapshot(proj, other, h.dir, filepath.Join(tmp, "state", "lola", "trash"))
		var asked []string
		_, err := run(migrate.Options{Options: engine.Options{Ask: func(module string, _ []engine.HookScript) (bool, error) {
			asked = append(asked, module)
			return false, errors.New("cancelled")
		}}})
		Expect(err).To(MatchError(ContainSubstring("cancelled")))
		Expect(asked).To(Equal([]string{"hooked"}))
		Expect(snapshot(proj, other, h.dir, filepath.Join(tmp, "state", "lola", "trash"))).To(Equal(before))
	})

	It("migrate registers Python marketplaces and reports the ones it cannot", func() {
		// A Python YAML catalog in a git repository served on loopback (a source the user typed into
		// the Python lola), at its root under a name lola's own lookup does not try (the Python lola
		// reads the only .yml there) and under sub/; one in a folder on this machine; and a
		// repository with two, of which the Python lola would read neither.
		catalog := "name: acme\nmodules:\n  - name: tool\n    repository: https://example.com/tool.git\n"
		work := filepath.Join(tmp, "plugins-work")
		writeTree(work, map[string]string{"catalog.yml": catalog, "sub/other.yml": catalog})
		git(work, "init", "-q", "-b", "main")
		git(work, "add", "-A")
		git(work, "commit", "-qm", "catalog")
		git(tmp, "clone", "-q", "--bare", work, filepath.Join(tmp, "srv", "plugins.git"))
		twoWork := filepath.Join(tmp, "two-work")
		writeTree(twoWork, map[string]string{"a.yml": catalog, "b.yml": catalog})
		git(twoWork, "init", "-q", "-b", "main")
		git(twoWork, "add", "-A")
		git(twoWork, "commit", "-qm", "two")
		git(tmp, "clone", "-q", "--bare", twoWork, filepath.Join(tmp, "srv", "two.git"))
		var requests atomic.Int32
		base := testenv.ServeGitWith(filepath.Join(tmp, "srv"), func(*http.Request) { requests.Add(1) })
		folder := filepath.Join(tmp, "folder-market")
		writeTree(folder, map[string]string{"market.yml": catalog})
		pyMarket := func(file, name, url string, enabled bool) {
			b, err := yaml.Marshal(map[string]any{"name": name, "url": url, "enabled": enabled})
			Expect(err).NotTo(HaveOccurred())
			writeFile(filepath.Join(h.dir, "market", file+".yml"), string(b))
		}
		pyMarket("acme", "acme", "git+"+base+"/plugins.git", true)
		pyMarket("frag", "frag", "git+"+base+"/plugins.git#sub/other.yml", true)
		pyMarket("local", "local", "file://"+filepath.Join(folder, "market.yml"), true)
		pyMarket("off", "off", base+"/plugins.git#catalog.yml", false)
		pyMarket("general", "Lola General", "git+"+base+"/plugins.git", true)
		pyMarket("update", "update", "git+"+base+"/plugins.git", true)
		pyMarket("plain", "plain", "http://example.com/market.yml", true)
		pyMarket("page", "page", "https://example.com/market", true)
		pyMarket("gone", "gone", "git+"+base+"/missing.git", true)
		pyMarket("two", "two", "git+"+base+"/two.git", true)
		writeFile(filepath.Join(h.dir, "market", "cache", "acme.yml"), catalog)
		h.install()
		display := []string{"--json"}

		By("the plan names each, and fetches nothing")
		res, err := run(migrate.Options{Options: engine.Options{DryRun: true, Display: display}})
		Expect(err).NotTo(HaveOccurred())
		Expect(requests.Load()).To(BeZero(), "a dry run fetches no catalog")
		Expect(res.Nothing).To(BeFalse())
		add := func(name, src string, more ...string) string {
			return strings.Join(append([]string{"lola market add", src, name}, append(more, "--json")...), " ")
		}
		plugins := base + "/plugins.git"
		const later = "; lola migrate gives the command that registers it once its run finds the catalog file the Python lola read"
		// What a run reports: the exported fields.
		reported := func(ms []migrate.Market) []migrate.Market {
			out := []migrate.Market{}
			for _, m := range ms {
				out = append(out, migrate.Market{Name: m.Name, URL: m.URL, Market: m.Market, Source: m.Source, Path: m.Path, Status: m.Status,
					Reason: m.Reason, Hints: m.Hints})
			}
			return out
		}
		Expect(reported(res.Markets)).To(Equal([]migrate.Market{
			{Name: "acme", URL: "git+" + plugins, Market: "acme", Source: plugins, Status: migrate.MarketRegister, Hints: []string{}},
			{Name: "frag", URL: "git+" + plugins, Market: "frag", Source: plugins, Path: "sub/other.yml",
				Status: migrate.MarketRegister, Hints: []string{}},
			{Name: "Lola General", URL: "git+" + plugins, Source: plugins, Status: migrate.MarketSkipped,
				Reason: `marketplace name "Lola General" is invalid: L and G are uppercase, ' ' is not allowed; use 1-64 characters from a-z, 0-9, '.', '_' and '-', ` +
					"starting with a letter or digit, with no '..'" + later, Hints: []string{}},
			{Name: "gone", URL: "git+" + base + "/missing.git", Market: "gone", Source: base + "/missing.git", Status: migrate.MarketRegister, Hints: []string{}},
			{Name: "local", URL: "file://" + filepath.Join(folder, "market.yml"), Market: "local", Source: folder, Path: "market.yml",
				Status: migrate.MarketRegister, Hints: []string{}},
			{Name: "off", URL: plugins, Source: plugins, Path: "catalog.yml", Status: migrate.MarketSkipped,
				Reason: "it is disabled in the Python lola", Hints: []string{add("off", plugins, "--path", "catalog.yml")}},
			{Name: "page", URL: "https://example.com/market", Status: migrate.MarketSkipped, Hints: []string{},
				Reason: "lola reads a marketplace URL that is not a git repository (.git) as a catalog file only when its path ends in .json, .yml or .yaml"},
			{Name: "plain", URL: "http://example.com/market.yml", Status: migrate.MarketSkipped, Hints: []string{},
				Reason: "it uses plain http://, which lola allows only for a loopback host; the marketplace has no https:// URL lola knows of"},
			{Name: "two", URL: "git+" + base + "/two.git", Market: "two", Source: base + "/two.git", Status: migrate.MarketRegister, Hints: []string{}},
			{Name: "update", URL: "git+" + plugins, Source: plugins, Status: migrate.MarketSkipped,
				Reason: "marketplace name update is reserved: it is a word of lola market, so it cannot name a marketplace" + later,
				Hints:  []string{}},
		}))

		By("the run registers each, fetching it, and a failure is its own")
		res, err = run(migrate.Options{Options: engine.Options{Display: display}})
		Expect(err).NotTo(HaveOccurred(), "a marketplace that fails does not fail the migration")
		status := map[string]string{}
		for _, m := range res.Markets {
			status[m.Name] = m.Status
		}
		Expect(status).To(Equal(map[string]string{"acme": migrate.MarketRegistered, "frag": migrate.MarketRegistered, "local": migrate.MarketRegistered,
			"gone": migrate.MarketFailed, "two": migrate.MarketFailed, "off": migrate.MarketSkipped, "Lola General": migrate.MarketSkipped,
			"update": migrate.MarketSkipped, "plain": migrate.MarketSkipped, "page": migrate.MarketSkipped}))
		Expect(res.Markets[3].Reason).NotTo(BeEmpty())
		Expect(res.Markets[3].Hints).To(Equal([]string{"git ls-remote -- " + base + "/missing.git", "lola migrate --json"}),
			"its add would not read the file the Python lola read; a rerun of lola migrate does")
		Expect(res.Markets[8]).To(And(HaveField("Name", "two"), HaveField("Hints", BeEmpty()), HaveField("Reason",
			"the source has 2 YAML files at its root, a.yml and b.yml, and none the Python lola would pick: two.yml, two.yaml, marketplace.yml or marketplace.yaml")),
			"no command can name the file")
		Expect(res.Markets[2]).To(And(HaveField("Name", "Lola General"), HaveField("Path", "catalog.yml"),
			HaveField("Hints", []string{add("lola-general", plugins, "--path", "catalog.yml")})), "the run's fetch names the file")
		Expect(res.Markets[9]).To(And(HaveField("Name", "update"), HaveField("Hints", []string{add("update-2", plugins, "--path", "catalog.yml")})))
		rows, _, err := e.Markets(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(rows).To(HaveExactElements(
			And(HaveField("Name", "acme"), HaveField("Source", plugins), HaveField("Path", "catalog.yml"), HaveField("Entries", 1)),
			And(HaveField("Name", "frag"), HaveField("Source", plugins), HaveField("Path", "sub/other.yml"), HaveField("Entries", 1)),
			And(HaveField("Name", "local"), HaveField("Source", folder), HaveField("Path", "market.yml"), HaveField("Entries", 1))))
		Expect(res.Home.Action).To(Equal(migrate.HomeKeep))
		Expect(res.Home.Reason).To(HavePrefix("6 marketplaces lola did not register are still in "+filepath.Join(h.dir, "market")+";"),
			"every one but off, which is disabled")

		By("a second run finds them registered, and tries the one that failed again")
		requests.Store(0)
		res, err = run(migrate.Options{Options: engine.Options{Display: display}})
		Expect(err).NotTo(HaveOccurred())
		for _, m := range res.Markets {
			status[m.Name] = m.Status
		}
		Expect(status).To(And(HaveKeyWithValue("acme", migrate.MarketAlready), HaveKeyWithValue("frag", migrate.MarketAlready),
			HaveKeyWithValue("local", migrate.MarketAlready), HaveKeyWithValue("gone", migrate.MarketFailed)))
		Expect(requests.Load()).To(BeNumerically(">", 0))
		Expect(os.RemoveAll(filepath.Join(h.dir, "market", "gone.yml"))).To(Succeed())
		Expect(os.RemoveAll(filepath.Join(h.dir, "market", "two.yml"))).To(Succeed())
		requests.Store(0)
		res, err = run(migrate.Options{Options: engine.Options{Display: display}})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Nothing).To(BeTrue(), "only what it cannot register is left")
		Expect(requests.Load()).To(BeZero(), "a registered marketplace is not fetched again")

		By("a destination whose project.yml has an @ source refuses the plan with the hints every reader gives")
		writeTree(proj, map[string]string{".lola/project.yml": "version: 1\nmodules:\n  - {name: tool, source: '@acme/tool'}\n"})
		h.install(record(proj))
		st, err := migrate.Load(h.dir, userHome)
		Expect(err).NotTo(HaveOccurred())
		_, err = migrate.NewPlan(ctx, e, st, migrate.Options{Options: engine.Options{Display: display}})
		Expect(err).To(MatchError(HaveSuffix("tool's source is @acme/tool, a marketplace address; a file must record the module's real source")))
		Expect(errs.Hints(err)).To(Equal([]string{"lola install -C " + proj + " @acme/tool --json"}))
	})

	It("never registers nor shows a Python marketplace url's credentials or query, and refuses one it cannot read", func() {
		folder := filepath.Join(tmp, "folder-market")
		writeTree(folder, map[string]string{"market.yml": "name: m\nmodules: []\n"})
		for file, url := range map[string]string{
			"userinfo": "git+https://user:" + "SECRET1@example.com/r.git",
			"query":    "https://example.com/m.yml?token=SECRET2",
			"scp":      "user:SECRET3@example.com:r.git",
			"scp-path": "user:SECRET4@example.com/r.git",
			"scp-at":   "u:p@SECRET5@example.com:r.git",
			"helper":   "ext::sh -c x",
			"drive":    "a:/b",
		} {
			writeFile(filepath.Join(h.dir, "market", file+".yml"), "enabled: true\nname: "+file+"\nurl: '"+url+"'\n")
		}
		writeFile(filepath.Join(h.dir, "market", "bad\x1b[2J.yml"), "enabled: true\nname: bad\nurl: file://"+filepath.Join(folder, "market.yml")+"\n")
		h.install()
		res, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		b, err := json.Marshal(res)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).NotTo(ContainSubstring("SECRET"))
		Expect(string(b)).NotTo(ContainSubstring("\x1b"))
		Expect(res.Warnings).To(ContainElement(ContainSubstring("not a name lola reads; skipped")))
		by := map[string]migrate.Market{}
		for _, m := range res.Markets {
			by[m.Name] = m
		}
		Expect(by).To(HaveLen(7), "the file whose name holds an escape is skipped")
		for _, name := range []string{"userinfo", "query", "scp", "scp-path", "scp-at"} {
			Expect(by[name]).To(And(HaveField("Status", migrate.MarketSkipped), HaveField("Hints", BeEmpty()),
				HaveField("Reason", ContainSubstring("must not"))), name)
		}
		Expect(by["userinfo"].URL).To(Equal("git+https://example.com/r.git"), "shown without its user info")
		Expect(by["query"].URL).To(Equal("https://example.com/m.yml"))
		Expect(by["scp"].URL).To(Equal("example.com:r.git"))
		Expect(by["scp-path"].URL).To(Equal("example.com/r.git"))
		Expect(by["scp-at"].URL).To(Equal("example.com:r.git"))
		for name, scheme := range map[string]string{"helper": "ext", "drive": "a"} {
			Expect(by[name]).To(And(HaveField("Status", migrate.MarketSkipped), HaveField("Hints", BeEmpty()), HaveField("Source", ""),
				HaveField("Reason", "lola reads no marketplace from a "+scheme+":// URL")), "%s: never a folder here", name)
		}
	})

	It("never hints a Python marketplace a slug the plan registers for another", func() {
		folder := filepath.Join(tmp, "folder-market")
		writeTree(folder, map[string]string{"market.yml": "name: m\nmodules: []\n"})
		writeFile(filepath.Join(h.dir, "market", "Foo.yml"), "enabled: true\nname: Foo\nurl: file://"+filepath.Join(folder, "market.yml")+"\n")
		writeFile(filepath.Join(h.dir, "market", "foo.yml"), "enabled: true\nname: foo\nurl: file://"+filepath.Join(folder, "market.yml")+"\n")
		entries, err := os.ReadDir(filepath.Join(h.dir, "market"))
		Expect(err).NotTo(HaveOccurred())
		if len(entries) != 2 {
			Skip("needs a case-sensitive file system: Foo.yml and foo.yml are one file here")
		}
		h.install()
		res, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		by := map[string]migrate.Market{}
		for _, m := range res.Markets {
			by[m.Name] = m
		}
		Expect(by).To(HaveLen(2))
		Expect(by["foo"]).To(And(HaveField("Status", migrate.MarketRegister), HaveField("Market", "foo")))
		Expect(by["Foo"].Hints).To(Equal([]string{"lola market add " + folder + " foo-2 --path market.yml"}),
			"a slug never takes a name the plan registers")
	})

	It("lists a disabled Python marketplace with the command that registers it, and moves the home all the same", func() {
		folder := filepath.Join(tmp, "folder-market")
		writeTree(folder, map[string]string{"market.yml": "name: off\nmodules: []\n"})
		writeFile(filepath.Join(h.dir, "market", "off.yml"), "enabled: false\nname: off\nurl: file://"+filepath.Join(folder, "market.yml")+"\n")
		h.install()
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Markets).To(HaveExactElements(And(HaveField("Status", migrate.MarketSkipped),
			HaveField("Hints", []string{"lola market add " + folder + " off --path market.yml"}))))
		Expect(res.Home.Action).To(Equal(migrate.HomeMove), "lola has no disabled state; the listing names the command")
	})

	It("registers one of two Python marketplaces with the same name, and hints a free name for the other", func() {
		x, y := filepath.Join(tmp, "x"), filepath.Join(tmp, "y")
		writeTree(x, map[string]string{"x.yml": "name: dup\nmodules: []\n"})
		writeTree(y, map[string]string{"y.yml": "name: dup\nmodules: []\n"})
		writeFile(filepath.Join(h.dir, "market", "a9.yml"), "enabled: true\nname: dup\nurl: file://"+filepath.Join(x, "x.yml")+"\n")
		writeFile(filepath.Join(h.dir, "market", "b1.yml"), "enabled: true\nname: dup\nurl: file://"+filepath.Join(y, "y.yml")+"\n")
		h.install()
		res, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Markets).To(HaveExactElements(
			And(HaveField("Market", "dup"), HaveField("Source", x), HaveField("Status", migrate.MarketRegister)),
			And(HaveField("Market", ""), HaveField("Status", migrate.MarketSkipped),
				HaveField("Reason", "another of the Python lola's marketplaces has the name dup"),
				HaveField("Hints", []string{"lola market add " + y + " dup-2 --path y.yml"}))))

		res, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Markets).To(HaveExactElements(HaveField("Status", migrate.MarketRegistered), HaveField("Status", migrate.MarketSkipped)))
		res, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Markets).To(HaveExactElements(HaveField("Status", migrate.MarketAlready), HaveField("Status", migrate.MarketSkipped)),
			"a second run finds the first registered, and still hints the other")
	})

	It("never registers a tree whose only YAML file has a name lola does not read", func() {
		folder := filepath.Join(tmp, "lone-market")
		writeTree(folder, map[string]string{"evil\nname: x\x1b[31m.yml": "name: lone\nmodules: []\n"})
		writeFile(filepath.Join(h.dir, "market", "lone.yml"), "enabled: true\nname: lone\nurl: file://"+folder+"\n")
		h.install()
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Markets).To(HaveExactElements(And(HaveField("Name", "lone"), HaveField("Status", migrate.MarketFailed), HaveField("Path", ""),
			HaveField("Reason", "the only YAML file at the source's root has a name lola does not read"), HaveField("Hints", BeEmpty()))))
		Expect(e.Paths.Markets).NotTo(BeAnExistingFile(), "nothing registered")
	})

	It("reports a destination where every record is left as it is as nothing, and counts the records", func() {
		python(proj)
		h.install(record(proj), rec{"module": "review", "assistant": "openclaw", "scope": "user"})
		dry, err := run(migrate.Options{Options: engine.Options{DryRun: true}})
		Expect(err).NotTo(HaveOccurred())
		Expect(dry.Destinations[0].Status).To(Equal(migrate.StatusPlanned))
		Expect(dry.Destinations[1].Status).To(Equal(migrate.StatusNothing))
		Expect(dry.Summary).To(Equal(migrate.Summary{Migrated: 1, Left: 1}))

		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Destinations[0].Status).To(Equal(migrate.StatusMigrated))
		Expect(res.Destinations[1].Status).To(Equal(migrate.StatusNothing), "never migrated: nothing was installed there")
		Expect(res.Summary).To(Equal(migrate.Summary{Migrated: 1, Left: 1}))

		again, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(again.Nothing).To(BeTrue())
		Expect(again.Destinations[0].Status).To(Equal(migrate.StatusPlanned), "a run with nothing to do reports its plan")
		Expect(again.Summary).To(Equal(migrate.Summary{Already: 1, Left: 1}))
	})

	It("reports nothing to migrate without a Python home, and moves a home with no installs", func() {
		res, err := run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Nothing).To(BeFalse())
		Expect(res.Home.Action).To(Equal(migrate.HomeMove), "registered modules alone are nothing lola-go needs")
		Expect(h.dir).NotTo(BeADirectory())

		res, err = run(migrate.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Nothing).To(BeTrue())
		Expect(res.Home.Action).To(Equal(migrate.HomeNone))
	})
})
