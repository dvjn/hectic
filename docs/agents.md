# Agents

Agents that speak the Model Context Protocol (MCP), such as Claude, connect to Hectic and work on work items as the person who connected them, with that person's roles.

## Connecting

Add the install's MCP server URL to the agent: `APP_URL` followed by `/mcp`. **Account → Connected Apps** shows it, ready to copy. For example, in Claude Code:

```sh
claude mcp add --transport http hectic https://hectic.example.com/mcp
```

The agent opens a page on Hectic. After the usual sign-in, it shows the app, who published it, and where its answer goes; **Allow** connects it. The page says when an app registered itself and Hectic can't confirm who made it.

**Account → Connected Apps** lists the apps connected, when each was last used, and **Disconnect**, which ends an app's access at once.

Hectic is the OAuth 2.1 authorization server for its own `/mcp` endpoint, as the MCP authorization spec describes. Apps either publish a client ID metadata document or register themselves; they get no secret, and PKCE stands in for one. An access token lasts an hour; the app renews it with a refresh token, which lasts 30 days and is replaced on each use. A suspended account's tokens stop working.

## What an Agent Can Do

| Tool | Needs | Does |
| --- | --- | --- |
| `list_workspaces` | | The workspaces you belong to. |
| `list_projects` | | A workspace's projects you can open. |
| `get_project` | viewer | Its types, workflows, fields, commands, links, views with their layouts and a calendar's date fields, quick filters, and automations (hooks, jobs, commands and computed fields, with their descriptions), and your role. |
| `search_work_items` | viewer | Work items by text in the key or title, a view's, or those quick filters keep, newest first, a page at a time. |
| `get_work_item` | viewer | One work item with its computed fields, children, links and recent history. |
| `create_work_item` | editor | A new work item. |
| `update_work_item` | editor | Title, description, tags, parent and fields, with a comment. |
| `transition_work_item` | editor | A move to another status. |
| `run_command` | editor | One of the project's commands. |
| `link_work_items`, `unlink_work_items` | editor | A link from one work item to another, added or removed. |
| `get_project_config` | maintainer | The config's source, and its problems if it doesn't load. |
| `edit_project_config` | maintainer | Replaces text in the config, as a new version. |
| `save_project_config` | maintainer | The whole config, as a new version. |
| `create_project` | member | A new project, from a config or the starter one. You maintain it. |
| `check_project_config` | member | Loads a config without saving it: its problems, or the project it defines. |
| `read_config_docs` | | The config docs and example configs. |

A config that doesn't load is refused with its problems, and so is a save or edit over a version someone has replaced since the agent read it; the version in effect stays.

The project's rules apply as in the browser: guards, required fields and hooks refuse a change with the reason, so the agent can correct it. Fields that point to people take handles, and fields that point to work items take keys. An agent can't delete work items.

A change made through an agent is the person's, and its history reads "via" the app's name; hooks see the app as `change.source.app`.

## Workspaces That Require SSO

A workspace that requires its own provider asks the same of agents: someone who hasn't signed in through the workspace's provider within a day gets an error naming the page to sign in at. Losing access at the provider so reaches agents within a day. The workspace's admins and instance admins are let in either way, as in the browser.

## Turning Agents Off

Agents are on by default. An instance admin turns them off under **Admin → Agents**, or the environment does with `MCP_ENABLED=false`, which then locks the switch. While they're off, the MCP endpoint and the OAuth endpoints answer 404, so connected agents stop at the next request and no new ones connect. Connections are kept: people still see and disconnect them under **Account → Connected Apps**, and they work again once agents are back on.

## Limits

Each person may make 120 MCP requests a minute, and 30 a minute to the OAuth endpoints.
