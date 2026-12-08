# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, jobs, and services.
- `routes/` — Route definitions (`web.go`, `api.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `actions/` — Domain operations shared by handlers, jobs and seeders: workspaces, projects and their config versions, user handles, work items (creating, updating, moving and deleting them with their history, hooks and chains, numbered per project or per type), queries, computed fields, the backend config functions call, commands, and the scheduler that runs jobs.
- `commands/` — Console commands.
- `jobs/` — Queued jobs.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.
- `engine/` — Loads a project's Lua configuration and runs its functions; the app reaches it as the configuration engine service (`services.From(ctx).ConfigEngine`), configured by the `CONFIG_ENGINE_*` settings. `engine/lua/` holds the sandbox prelude and the `hectic.*` modules configs require; `engine/luau/` runs Luau through a Rust static library (`engine/luau/crate`, on mlua) linked with cgo.

## Commands

- Build the Luau runtime library (needed before any Go build or test; rebuild after changing `engine/luau/crate`): `mise run build:luau`. Its tooling (Rust, zig, cargo-zigbuild) lives in `engine/luau/mise.toml`. For arm64: `mise run build:luau linux/arm64`, then `GOARCH=arm64 go build`.
- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `ui-sdk` — Composing ui-sdk components, building ones it doesn't ship, and testing them. Pinned in `skills-lock.json`.

## UI SDK

Interactive components (popups, menus, listboxes, command palette, drag to reorder, keyboard navigation) are built with ui-sdk (`@ui-sdk/react`, `@ui-sdk/core`). Before using it, follow the `ui-sdk` skill, and read `node_modules/@ui-sdk/react/docs/llms.txt`. To build a new component, also search `node_modules/@ui-sdk/react/docs/core.md` by heading, and read `rendering.md` next to it.

## UI Conventions

- Sizes: `h-row` (28px) for nav, menu and list rows and the footer; `h-control` (32px) for buttons, inputs and header strips; `h-bar` (48px) for top bars and dialog headers. Otherwise standard Tailwind steps; no bracketed pixel values.
- One 16px gutter (`px-4`).
- A row reads, left to right: an icon (Lucide, size 14, muted), the label, muted secondary text, then the shortcut keycap.
- Shortcuts are always visible, as a `Kbd` keycap on the right of the button or menu item they trigger. The sidebar shows none. The footer lists the page's keys.
- The current location is amber text (`text-accent-text`). In a menu it also gets a check, in the icon column on the left; pickers mark a selected value with a check on the right.
- Hover is a background highlight (`hover:bg-soft`), never a border change. Borders change only for focus.
- Keyboard focus is one style everywhere, `focusRing` in `components/ui/styles.ts`: a 2px amber ring inside the element's edge; on a filled button it sits outside, past a 2px gap, since inside a fill it reads as a border. Fills (`hover:bg-soft`, a menu's highlighted item) are pointer feedback only; they're too faint to show focus.
- A page's work items are one keyboard group (`WorkItemNav`): arrows move to the nearest work item, Enter opens it, Esc lets go. While nothing has focus, Tab or an arrow enters it first.
- Amber fill is for the primary button only. Danger is red text with its icon.
- Breadcrumbs show containment only: project, parent work item, work item. Views aren't containers.

## Page Data Conventions

- Pages read and write through Inertia: page visits, `router` calls and forms. Data a page loads on demand is an `inertia.Optional` prop that the client fetches with `router.reload({ only, data, preserveUrl: true })`.
- Page props that cost a query are `inertia.Lazy`, so a partial reload runs only the props it asks for.
- The sidebar's props are shared by `scope.Workspace` and `scope.Locate` with `inertia.Share`; `AppShell` reads them from the page, and handlers add only the page's own props.
- Send a page only what it shows. Work item pickers search the `matches` prop (`scope.Matches`, `useWorkItemSearch`) and hold just their current values.
- Filter, de-duplicate and group in SQL, in one query per page section; Go code works on the rows that query returns.
- Forms use `useForm`, with the submit button disabled while `processing`. Inline field edits save with `router.patch`.
- What opens a work item is a `<Link>`: cards are links, and table rows carry one on the title, so new tabs and middle clicks work.
- Key React lists by id or value.
- Page files hold the page; its parts live in `components/` (view layouts in `components/views/`).
