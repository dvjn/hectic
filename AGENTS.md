# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, jobs, and services.
- `routes/` — Route definitions (`web.go`, `api.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `actions/` — Domain operations shared by handlers, jobs and seeders: workspaces, projects and their config versions, user handles, work items (creating, updating, moving and deleting them with their history, hooks and chains, numbered per project or per type), queries, computed fields, keeping fields that are each other's inverse in step, the backend config functions call, commands, and the scheduler that runs jobs.
- `commands/` — Console commands.
- `jobs/` — Queued jobs.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.
- `engine/` — Loads a project's Lua configuration and runs its functions; the app reaches it as the configuration engine service (`services.From(ctx).ConfigEngine`), configured by the `CONFIG_ENGINE_*` settings. `engine/lua/` holds the sandbox prelude and the `hectic.*` modules configs require; `engine/luau/` runs Luau through a Rust static library (`engine/luau/crate`, on mlua) linked with cgo.

## Commands

- Build the Luau runtime library (needed before any Go build or test; rebuild after changing `engine/luau/crate`): `mise run build:luau`. Its tooling (Rust, zig, cargo-zigbuild) lives in `engine/luau/mise.toml`. For arm64: `mise run build:luau linux/arm64`, then `GOARCH=arm64 go build`.
- Run every check CI runs: `mise run check` (one of them: `mise run check:<name>`, e.g. `check:test`)
- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)
- Build release binaries, tarballs and the container image: `mise run dist`, `mise run package`, `mise run image`

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Access: workspace roles (admin, member) and project roles (viewer, editor, maintainer) live in `models/access.go` and `models/workspace.go`. A handler that changes a project calls `s.Allow(r, models.Editor)` (or `Maintainer`) after `scope.Find`/`Locate`, which already require a viewer; lists of projects come from `models.VisibleProjects`. A workspace keeps at least one admin: role changes and removals go through `actions.ChangeRole` and `actions.RemoveMember`, which refuse the last one. Instance admins (`users.is_admin`) manage accounts, and see the list of workspaces and make a workspace's member an admin; they open a workspace only as a member of it.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, two-factor authentication, personal access tokens, password confirmation, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
- `ui-sdk` — Composing ui-sdk components, building ones it doesn't ship, and testing them. Pinned in `skills-lock.json`.

## UI SDK

Interactive components (popups, menus, listboxes, command palette, drag to reorder, keyboard navigation) are built with ui-sdk (`@ui-sdk/react`, `@ui-sdk/core`). Before using it, follow the `ui-sdk` skill, and read `node_modules/@ui-sdk/react/docs/llms.txt`. To build a new component, also search `node_modules/@ui-sdk/react/docs/core.md` by heading, and read `rendering.md` next to it.

## UI Conventions

- Sizes: `h-row` (28px) for nav, menu and list rows (36px in the phone's sidebar) and the footer; `h-control` (32px) for buttons, inputs and header strips; `h-bar` (48px) for the header, the sidebar's top row, and dialog headers. Otherwise standard Tailwind steps; no bracketed pixel values.
- One 16px gutter: text and icons start and end on it (`px-4`), in a box or not. So a box in a strip (Search, a filter bar's controls, the header's buttons) sits 8px from the strip's edges, the same as above and below it, and its own padding brings what's in it to the gutter.
- Two surfaces: the frame around a page (the sidebar, the header, the footer) is `chrome`, and the page is `bg-bg`. What opens over the frame (a popup, a dialog) is `canvas`; the top row's lists are `raised`, in the fill of the button that opened them. Separators are one colour everywhere, `border-line`: a changed background needs no stronger line. In `chrome`, `bg-soft` is a step stronger, so the same hover classes work on both.
- The sidebar lines up with the page: its top row with the header, Search with a view's filter bar, then the Projects heading with the rows under it. A line closes each of these and each side of the open project, so they run on into the page's.
- Text has three roles: semibold is a name that heads something (the page, the workspace, the open project, a column of a board, a section), `heading` (`components/ui/styles.ts`: small, uppercase, muted) names a table's columns or a part of a page, and the rest is body. A table's column names stay in view while its rows scroll (`columnHead` in views).
- Lines inside a page are `border-line`; a control's border (button, input, checkbox) is `border-line-strong`.
- Below `md` (phones, small tablets) the sidebar is a drawer opened from the header, the header wraps its actions under the breadcrumb, tab strips and tables scroll sideways inside their section, fields go full width, boards snap per column, lists show secondary columns as a muted line under the title, a calendar is an agenda of its days, the work item's fields go under its description, before the activity, and keycaps and the footer hide. Nothing essential is hover-only: show it always below `md`. At `md` and up, the desktop layout.
- Every signed-in page is in `AppShell`, with one sidebar (`components/shell/Sidebar.tsx`): the top row, Search, and the Projects list with the open project's views. The top row (`Switchers.tsx`) is the person's initials, then the workspace; each opens its list under the row, as wide as the sidebar and over the rest of it. A workspace is a text row; an action (Account, Sign Out, the open workspace's Workspace Settings, for its admins, and "New Workspace" under the workspaces) has its icon. A page outside a workspace (Account, Admin) calls `scope.Outside`, and gets the sidebar of the workspace opened last; with no workspace the switcher reads "Workspaces" and there's no Projects list. The pages before the app (sign-in, first account, first workspace) are in `CentredShell`: a centred column, and below `md` the whole screen, under a header strip, with 48px controls and 16px text. A not found or forbidden page (`pages/Error.tsx`) keeps the shell too: `scope.Around` shares the sidebar of the workspace and project in its path, and a handler names what's missing with `scope.Missing`. A project someone can't open gets the same page as one that doesn't exist.
- Settings are four levels, each a `Section` (`components/shell/sections.ts`) its pages pass as `section`: Admin (the instance), Account (the person), Workspace Settings and Project Settings. A new settings page joins the level it belongs to, as a link in its `Section`.
- The sidebar is the same on a settings page: it never lists a level's pages. What a level configures is amber while a page of it is open: the workspace's name in the top row, the project's name, and for Account and Admin the initials in the top row. The list under a project holds only its views. Its settings pages, Configuration and Access, are items of their own (maintainers): in a "…" menu on the open project's row, which shows over the project's key on hover and focus (beside the key below `md`), in the project's breadcrumb menu, and in the command palette. The person's list has Account and Admin, each opening the level's first page.
- A level's pages are tabs: `AppShell` draws them in an `h-control` strip under the header, each with its icon, Title Case, the current one amber with an amber underline. The breadcrumb stops at the level ("Workspace Settings", "Account", "Admin"; a project's reads project / "Settings"), so a settings page passes no `title`.
- Icons on the sidebar's right edge (chevrons, "+") are size 14 and end at the gutter, in one column; an icon button there takes `edge` (`components/shell/styles.ts`).
- A work item's page is a column of its name, status with its actions, description and activity, beside its fields as rows: the name left, the value right (`Field`'s `row`; long text keeps its name above).
- A settings page is `PageBody` with `PageSection`s: forms `md:max-w-sm`, lists in `Table`. A one-line form puts its button beside the fields (`flex-wrap items-start`, `mt-6` on the button; `md:mt-6` when a full-width field leaves it alone on the next line on a phone), so an error under a field doesn't move it.
- Icons are Lucide, size 14, in the plainest variant of a glyph (`Trash`, `Box`; not `Trash2`, `Boxes`); settings is the `Settings` gear.
- A menu or list row reads, left to right: an icon (Lucide, size 14, muted unless the config colors it), the label, muted secondary text, then the shortcut keycap. In the sidebar, Search, a control, has its icon and keycap. Project and view rows have the icons the configs give them: project names line up after theirs once any project has one, a view's icon is under the start of the project's name, and every label under the project lines up after it. Below `md` the breadcrumb shows only the current page's icon.
- A config names icons, and their colors, for its project, types, views, fields, statuses, select options, named transitions, commands, quick filters and declared columns. They show beside the name wherever it does, never instead of it, through `components/Icon.tsx`, except in prose (the activity, toasts, questions); a list keeps the icon column while any of its rows has one. An icon and its color are one value (`engine.Icon`; a page gets `bug`, `bug:red`, or `:red` for a dot), so pass it along whole. `mise run build:icons` rewrites the names and shapes after a lucide-react update. Status, type, tags, parent and the timestamps have the app's own icons, only in a project that gives a field one: ask `fieldIcon` (`components/schema.ts`), which decides. A project's are stored in `projects.icon` and `projects.color` when its config is saved, so a list of projects loads no configs.
- Ctrl+K (⌘K), or the sidebar's Search, opens the command palette (`components/shell/CommandPalette.tsx`), the one dialog that isn't a form: a page puts what it can do first, as `AppShell`'s `commands`; the shell adds the project's views, the workspace's projects and the settings levels, and in a project what's typed also finds work items (the shared `found` prop, `?find=`).
- Shortcuts are always visible, as a `Kbd` keycap on the right of the button or menu item they trigger. The sidebar shows only Search's. The footer lists the page's keys. A form's submit button shows no ↵: Enter submitting the form is a given; a text area that submits with ⌘↵ shows that.
- The current location is amber text (`text-accent-text`), with an amber bar on the edge (`shadow-here`) in the sidebar. A menu marks at most one item, with no check: its icon, if it has one, is amber too, over any color of its own. Pickers mark a selected value with a check on the right.
- Hover is a background highlight (`hover:bg-soft`), never a border change. Borders change only for focus. On a `bg-line` fill (a calendar's bar) hover is `bg-line-strong`.
- Keyboard focus is a 2px amber ring, from `components/ui/styles.ts`. On a button (`Button`, `IconButton`, a menu's trigger, a dialog's close, a checkbox) it sits outside, past a 2px gap (`buttonRing`), never on the border or fill. On inputs, links and rows (the sidebar, lists, tabs, breadcrumbs) it sits inside the edge (`focusRing`), so a scrolling list never clips it. Fills (`hover:bg-soft`, a menu's highlighted item) are pointer feedback only; they're too faint to show focus.
- A page's work items are one keyboard group (`WorkItemNav`): arrows move to the nearest work item, Enter opens it, Esc lets go. While nothing has focus, Tab or an arrow enters it first. A plain backlog uses `WorkItemOrder`, the same group plus a mouse drag and Space to pick one up for the arrows to move; boards and backlog sections keep their native drag between groups, with `landing` placing the drop, and `usePickUp` doing the same Space pick-up across cells or sections.
- Leaving a work item with Esc brings its view back as it was: filters, month and rows loaded, the scroll, and the focus on that work item (`components/lastView.ts`; what a view shows for a work item carries `data-place`). The sidebar marks that view on the work item's page.
- A browser tab reads page · project · Hectic. `AppShell` makes it from the title; a page whose title says too little passes `tab` (a work item's key and title).
- Amber is the app's own: where the person is, focus, and as a fill the primary button only. A config can't use it; its colors (`--red` to `--pink` in `app.css`) are for its icons only, low in chroma so amber stays the strongest, at 3:1 or more on every fill. They show on a page and in what opens over it, never in the frame (`chrome`: the sidebar, header and footer) or where amber marks the person's place: one rule in `app.css` decides, so a component just passes the icon. Danger is red text with its icon; a red icon beside plain text is the config's.
- Breadcrumbs show containment only: project, parent work item, work item; or project, settings level. Views and a level's tabs aren't containers.
- Wording is terse and specific. Buttons are Title Case verbs ("Add Member", "Use SSO"); a page that is one edit form just says "Save". Labels and hints are sentence case. It's "SSO", never "single sign-on". A status is one or two words ("Verified", "Record missing"). An error says what's wrong, then what to do, and shows at its field or row.
- A page or view with nothing in it is `Empty` (`components/Empty.tsx`): what's missing in a few words, and the button for the next step (create the first one, or Clear Filters). A list says how many work items it has at the end of its filter bar.
- A list's columns are as narrow as their values, cut off past `max-w-56` (`max-w-32` below `lg`); the title takes the rest.
- A table row's actions are a "…" menu (`Ellipsis` `IconButton`, `Menu`) in its last cell; a row with none shows no button. What opens the row's thing is the link on its name. An action that needs input or a confirmation opens inline, in or under the row, with Cancel.
- Someone whose role can't change a page sees `ReadOnly` in the header's actions, and disabled controls.
- A value to take elsewhere (a redirect URI, a DNS record, a one-time password) is a `CopyValue`.
- An instance setting resolves from the environment first, then the `instance_settings` table, then its default (`actions.LoadInstallSSO`). One the environment sets shows locked: a disabled control with "Set by `VARIABLE`" as its hint. A section the environment sets whole shows `ReadOnly` (`why="Set by the environment"`) and a disabled Save.

## Page Data Conventions

- Pages read and write through Inertia: page visits, `router` calls and forms. Data a page loads on demand is an `inertia.Optional` prop that the client fetches with `router.reload({ only, data, preserveUrl: true })`.
- Page props that cost a query are `inertia.Lazy`, so a partial reload runs only the props it asks for.
- The sidebar's props are shared by `scope.Workspace` and `scope.Locate` (which loads the project's views itself when the handler loads no config) with `inertia.Share`, outside a workspace by `scope.Outside`, and by `share` in `bootstrap/app.go` (the user and the switcher's workspaces); `AppShell` reads them from the page, and handlers add only the page's own props.
- Send a page only what it shows. Work item pickers search the `matches` prop (`scope.Matches`, `useWorkItemSearch`), user pickers the `people` prop (`scope.People`; in a project `scope.ProjectPeople`, only those who can open it; `usePeopleSearch`), and both hold just their current values.
- A list that can grow without bound (accounts, members, workspaces, domains) is never sent whole. Its page gets one page of it, `scope.PageSize` rows from a query narrowed by `?q=` (`scope.Search`, `scope.Matching`, `scope.Page`), and shows `ListSearch` and `Pager` (`components/ListTools.tsx`). Those keep `q` and `page` in the URL, so a redirect back after a change returns to the same rows. The sidebar's switcher lists the first 20 workspaces; the rest are on the Workspaces page.
- A view's filter bar lives in the URL (`?status=todo,doing&assignee=me,none&q=login`, read by `barOf` in `handlers/views/bar.go`); a link to another address of the same view keeps it (`barParams`), and changing it drops the paging params.
- Filter, de-duplicate and group in SQL, in one query per page section; Go code works on the rows that query returns.
- Forms use `useForm`, with the submit button disabled while `processing`. Inline field edits save with `router.patch`.
- What opens a work item is a `<Link>`: cards are links, and table rows carry one on the title, so new tabs and middle clicks work.
- Every link to a work item previews it on hover, in the one `WorkItemCard` that `AppShell` renders. A link that reads as its key is a `WorkItemLink`, which previews on keyboard focus too. A card or row is a `WorkItemPreview` (`components/WorkItemLink.tsx`), for the pointer only, and the card opens at the pointer. Option lists (pickers, the command palette) have none.
- A card, on a board or as a preview, shows what the config's `h.card` lists: `engine/cards.go` reads it (`CardOf` picks a board's), `components/CardBody.tsx` draws it in both places, and the page gets computed fields only for the names it has. A board leaves out what its groups say (`says` in `handlers/views/views.go`), and cards already drawn from the project's card have no preview. Without a card, a board draws the key, type, title and `show`, and the preview the key, type, status, title and description.
- Key React lists by id or value.
- Page files hold the page; its parts live in `components/` (view layouts in `components/views/`).
