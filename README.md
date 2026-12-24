# TickBox

`tickbox` is a keyboard-driven terminal task manager built with Go, Bubble Tea v2,
Lip Gloss v2, Bubbles v2, and an embedded SQLite database. It uses the pure-Go
`modernc.org/sqlite` driver, so the installed program has no C dependency.

**Website:** [fadyelgendy.github.io/tickbox](https://fadyelgendy.github.io/tickbox/)

![tickbox main view in a terminal with an Omarchy theme](docs/screenshot.png)

<sub>Colours follow your terminal theme. Shown here in foot with an Omarchy theme.</sub>

## Features

- Projects, tasks, colored tags, priorities, notes, and subtasks (ticking the last open subtask marks the task done)
- Notes are Markdown: edit them in a rich editor with a formatting toolbar in the desktop app, with Markdown shortcuts and a live preview in the terminal, and read them rendered everywhere
- All / Today / Upcoming / Done views with live counts
- Kanban board (`To do`, `In progress`, `Done`) across all projects or a single project, with drag-and-drop, filters, sorting, inline quick-add, and keyboard navigation
- Sidebar project filtering and tag filtering
- File attachments: attach one or many files to a task, preview text and
  pictures in the app, open them with their app; agents get them too
- Natural-language due dates (`today 9am`, `fri 15:00`, `in 3d`, `dec 20`)
- Fuzzy search over titles, notes, and tags
- Toggle, delete confirmation, priority cycling, project movement, and in-memory undo
- Toast notifications, help overlay, and responsive panes
- Work on several tasks in parallel: timers run side by side, and agents can
  work on different tasks of the same project at once
- A sound alert when a task is done or an agent finishes
- AI agents: assign Claude Code or Codex to a task and, once you start the
  task, it works on it in the project's folder, following your rules; plus an MCP server (`tickbox mcp`)
- Conversation mode: talk a task through with Claude Code or Codex before
  (or while) it is worked on; the agent reads the project to answer but
  doesn't change files, and an agent assigned later gets the conversation
- An assistant you can chat with from anywhere (`ctrl+g`), outside of any
  task: ask about your tasks and projects, ideas, code or writing
- Embedded SQLite migrations with WAL and foreign keys enabled
- Follows your terminal's colour theme (background, text and ANSI colours)
- `NO_COLOR` support and graceful fallback for limited-color terminals
- A desktop app (`tickbox-gui`) for people who'd rather not use a terminal;
  it shares the same tasks and updates live alongside the terminal app

## Install

**Homebrew (macOS, Linux):**

```sh
brew install --cask fadyelgendy/tap/tickbox
```

**Arch Linux (AUR):**

```sh
yay -S tickbox-bin   # or paru -S tickbox-bin
```

**Prebuilt binary (Linux, macOS, Windows):** download the archive for your
platform from the [latest release](https://github.com/fadyelgendy/tickbox/releases/latest),
unpack it, and put `tickbox` somewhere on your `PATH`:

```sh
# Example: Linux x86_64
curl -LO https://github.com/fadyelgendy/tickbox/releases/latest/download/tickbox_Linux_x86_64.tar.gz
tar -xzf tickbox_Linux_x86_64.tar.gz tickbox
sudo install tickbox /usr/local/bin/
```

**With Go** (1.27 or newer):

```sh
go install github.com/fadyelgendy/tickbox/cmd/tickbox@latest
```

For local development:

```sh
make build
./tickbox --seed
```

`--seed` only inserts sample tasks when the selected database is empty.

## Usage

```sh
tickbox                 # use the platform default data location
tickbox --seed          # seed an empty database with sample tasks
tickbox --db ~/tasks.db # use a custom SQLite database
tickbox --theme light   # tickbox's own light colours (or dark)
tickbox --sound=false   # no sound when a task is done (or TICKBOX_SOUND=off)
tickbox --notify=false  # no OS notification when a task is done (or TICKBOX_NOTIFY=off)
tickbox --version
```

### Colours

By default tickbox asks the terminal for its colours at startup and builds its
palette from them, for light and dark themes alike: text and background from
your theme, borders and panels mixed between the two, and accents from the
theme's ANSI colours (magenta for focus, red/yellow/green for priorities, blue
for info). Switching terminal themes is picked up the next time tickbox starts.

If a terminal doesn't report its colours, tickbox uses its own light or dark
palette, picking light when `COLORFGBG` says the background is light. You can
choose either explicitly with `--theme light`, `--theme dark`, or
`TICKBOX_THEME=light|dark`.

### Sound alerts

tickbox plays a short sound when a task is marked done or an agent finishes
its run (ready for review or failed), whether you, the desktop app or an agent
did it. The terminal app uses your system's "complete" sound (`pw-play`,
`paplay` or `canberra-gtk-play` on Linux, `afplay` on macOS, the system sound
on Windows) and rings the terminal bell if none is available. Turn it off with
`--sound=false` or `TICKBOX_SOUND=off`. In the desktop app, the bell button in
the top bar turns it on and off.

### Notifications

Along with the sound, tickbox shows an OS notification naming what finished:
"Task done", "Agent finished: ready for review" or "Agent run failed" with the
task's title, or a short list when several finish at once. It uses
`notify-send` on Linux, Notification Center (through `osascript`) on macOS and
a toast on Windows. Turn it off with `--notify=false` or `TICKBOX_NOTIFY=off`.
In the desktop app, the speech-bubble button next to the bell turns it on and
off. If the terminal and desktop apps are both open, each shows its own
notification.

When an agent stops to ask you something or needs your approval (see
[Answering agents](#answering-agents)), tickbox rings and shows "Claude Code
needs your answer: *task*" (or "needs your approval") with the question.

### Updates

When a new release is published, tickbox offers it when it starts (the
desktop app also checks twice a day while open). Choose **Update now** (`u`
in the terminal) to download it, check it against the release's checksums
and replace the program in place, then restart into it. **Later** (`esc`)
keeps the offer: press `U` in the terminal or the **Update** button in the
desktop app's top bar. **Skip this version** stops asking until the next
release. If a package manager installed tickbox (Homebrew, the AUR), update
it there instead. Turn the check off with `TICKBOX_UPDATES=off`; builds from
source never check.

## Keyboard shortcuts

### Navigation and views

| Key | Action |
| --- | --- |
| `↑` / `k` | Move up |
| `↓` / `j` | Move down |
| `g` / `G` | Jump to top / bottom |
| `tab` | Move to next pane |
| `shift+tab` | Move to previous pane |
| `1` / `2` / `3` / `4` | All / Today / Upcoming / Done |
| `K` | Open Kanban board |
| `ctrl+g` | Open / close the assistant (from any screen) |
| `enter` | Focus details; pin/unpin them on narrow terminals |
| `?` | Toggle help |
| `q` / `ctrl+c` | Quit |

### Tasks

| Key | Action |
| --- | --- |
| `a` | Add task |
| `e` | Edit selected task |
| `x` / `space` | Toggle done |
| `d` | Delete with confirmation |
| `p` | Cycle priority |
| `m` | Move to project: type to filter, `↑`/`↓` to choose, `enter` to move |
| `A` | Assign an AI agent to the task, stop the one working on it, or resume one that was stopped or interrupted |
| `L` | Show the agent's log |
| `f` | Attachments: attach, preview, open and remove the task's files |
| `u` | Undo last toggle, delete, priority, or move |
| `ctrl+s` | Save form |
| `esc` | Cancel form / confirmation |
| `tab` / `shift+tab` | Next / previous form field |
| `←` / `→` | Cycle project or priority |
| `enter` on Due | Open the calendar (type dates like `fri 3pm` directly, too) |
| `↑` / `↓`, `enter` on Tags | Pick one of your existing tags shown after the cursor and add it (`→` at the end adds it too); new tags can still be typed |

#### Notes and Markdown

Notes are Markdown, so they stay readable everywhere (the terminal app, the
desktop app, the agent prompt, and the MCP server). `- [ ] item` lines become
the task's checklist, exactly as before.

- **Desktop app**: the Notes field is a rich editor with a formatting toolbar
  (headings, bold, italic, strike, code, lists, checklists, quotes, links,
  rules). Markdown shortcuts work as you type (`#`, `-`, `1.`, `>`, `**bold**`,
  `` `code` ``), and the **Rich / Markdown** switch shows the raw source, with
  a live preview as you type. `ctrl+b`/`ctrl+i`/`ctrl+e`/`ctrl+k` format text,
  and `ctrl+z`/`ctrl+shift+z` undo and redo.
- **Terminal app**: type Markdown directly. `ctrl+p` toggles a live preview
  inside the Notes box, `alt+b`/`alt+i`/`alt+c`/`alt+k` insert bold, italic,
  code and links, and `alt+h`/`alt+l`/`alt+t`/`alt+q` turn the current line
  into a heading, bullet, checklist or quote. `enter` continues lists and
  checklists (press it again on an empty item to leave the list).

Notes are rendered as Markdown in the task details pane and the Task details
screen, with headings, lists, code and inline styles; links open in your
browser.

#### Attachments

Press `f` on a task to open its attachments: the files on the left, a preview
of the selected one on the right (text files are shown as text, pictures are
drawn in the terminal). `a` attaches files: type or paste one or more paths,
or drop files from your file manager onto the terminal. Paths can be quoted,
use `~`, or be patterns like `~/shots/*.png`. `o` opens the selected file with
its app, `d` removes it, `y` shows where it's stored and `esc` closes.

tickbox keeps its own copy of each file, in an `attachments` folder next to
the database, so moving or deleting the original doesn't break the task.
Deleting a task keeps its files for a day so `u` can bring them back.

In the calendar: arrow keys (or `h`/`j`/`k`/`l`) move by day and week, `[` / `]`
change month, `tab` moves to the hour and minute (`↑`/`↓` adjust, minutes in
5-minute steps), `t` jumps to today, `enter` sets the date, `backspace` clears it,
and `esc` goes back to the form without changes.

### Projects and tags

Focus the sidebar with `tab`, then:

| Key | Action |
| --- | --- |
| `n` | New project: its name and, optionally, its agent settings in one dialog (`ctrl+s` to save, `esc` to cancel) |
| `r` | Rename selected project |
| `e` | Agent settings: the project's source location and agent rules |
| `d` | Delete selected project together with its tasks (asks first) |

### Home

TickBox opens on **Home**, at the top of the sidebar. Home takes the whole
window, with its content centered on large screens, and shows:

- stats cards: open, due today, overdue, upcoming, running, and done today;
- charts: tasks done and time tracked per day over the last 14 days, and open
  tasks by project (the terminal app adds open tasks by priority);
- a table of the tasks being worked on in any project: started, timed, or
  with an agent at work.

Home has no sidebar or detail pane. In the terminal app, `tab` brings the
sidebar back to pick a project. Single-clicking a running task on Home (or
pressing `enter` in either app) opens a full two-column **Task details**
screen: all task details on the left and the agent's live, realtime output
stream on the right (`esc` returns to Home). In the desktop app, click a
number to open the tasks it counts on the Kanban board, or a project to open its
task list; typing in the search box lists matches from every project. Use the
task keys on a running task as usual (`s` stops its timer, `L` opens its
agent log, and so on); on a short
terminal the charts make room for the running table. Projects list only
their own tasks; running ones are tinted.

There is no built-in Inbox any more. A task saved without a project goes to
the first project (or a new "General" project if there are none). An old
Inbox that still has tasks stays as an ordinary project; an empty one is
removed.

### Kanban board

Click **Kanban** at the top of the desktop app (or press `K` in either app) to open
a full-window board showing tasks in **To do**, **In progress**, and **Done**
columns.

- Drag cards between columns in the desktop app, click a card's quick move
  arrows, or use `[` / `]` (`shift+←` / `shift+→`) in either app; moving to
  **In progress** starts any queued agent, moving back to **To do** or **Done**
  cleanly stops running timers and agents, and `u` undoes status moves.
- Filter the board by project (`P` in the terminal), priority (`F`), due
  window (`D`: overdue, today, upcoming), tag (`#`), or live search (`/`), and
  change sort order (`o`). In the desktop app, the **Done** column also offers
  **All / 7d / Today** windows.
- Create tasks directly in any column with `+ Add task` (inline quick-add or
  the full form) or `a` in the active column.
- Click any card (or press `enter`) to open the two-column **Task details**
  screen; `esc` returns straight back to the Kanban board.

`↑`/`↓` continue past the last project into the tag list. With a tag selected:

| Key | Action |
| --- | --- |
| `enter` | Filter tasks by the tag across all projects (press again to clear) |
| `r` | Rename the tag on every task that uses it |
| `d` | Delete the tag and remove it from its tasks (the tasks are kept) |

The sidebar only lists tags that at least one task uses. A tag that falls out
of use is hidden but keeps its colour if you use it again.

### Time tracking

| Key | Action |
| --- | --- |
| `s` | Start the timer on the selected task, or stop it if it is already running there |
| `t` | Open the time report |

Several tasks can be started and timed in parallel: starting one leaves the
others running, and `s` on a running task stops just that one. Starting a
to-do task moves it to in progress, and marking a task done stops its timer.
The detail pane shows the running session and the total time logged on the
task; the status line shows the most recently started timer from any view,
with a count of the others (`+2 running`).

The time report lists every task with time logged, longest first, with its
project, session count and total, plus a grand total. Use `←`/`→` to switch
between today, this week (from Monday) and all time; a session that crosses
the start of the period only counts the part inside it. `t` or `esc` closes it.

Every session is stored in the `time_entries` table (`task_id`, `started_at`,
`ended_at`, UTC RFC 3339), so you can query your history directly:

```sh
sqlite3 ~/.local/share/tickbox/tickbox.db \
  "SELECT t.title, SUM(strftime('%s', COALESCE(e.ended_at, 'now')) - strftime('%s', e.started_at)) / 60 AS minutes
   FROM time_entries e JOIN tasks t ON t.id = e.task_id GROUP BY t.id ORDER BY minutes DESC"
```

### Filtering and sorting

| Key | Action |
| --- | --- |
| `/` | Fuzzy filter titles, notes, and tags |
| `#` | Filter by tag |
| `o` | Cycle due, priority, created, and title sort |
| `h` | Hide/show completed tasks |
| `esc` | Clear active filter |

## AI agents

tickbox can hand tasks to AI coding agents such as Claude Code and Codex.

### Agents screen

Select **Agents** in the terminal app's sidebar (or at the top of the desktop
app) to see every available agent. Agents found on your machine are
flagged as **Installed** with their path; agents that aren't installed yet have
an **Install** button (`enter` or `i` in the terminal) that opens that agent's
installation webpage in your browser. Press `r` (or **Check again** in the
desktop app) after installing an agent to refresh its status.

### Agent settings

Manage each agent without leaving the Agents screen: press `s` on an agent in
the terminal (or click **Settings** on its card in the desktop app) to open its
settings, and change any of these:

- **Enabled**: turn the agent off to hide it from the task form and the assign
  picker until you turn it back on.
- **Binary path**: point at a different executable when it isn't on `PATH` or
  you want a specific version (leave blank to auto-detect).
- **Model** and **reasoning effort**: the model and effort level every run of
  that agent uses (`--model`/`--effort` for Claude Code, `-m`/
  `model_reasoning_effort` for Codex). Blank keeps the CLI's own default.
- **Extra CLI flags**: any other arguments to pass, for example
  `--max-budget-usd 5`.
- **Default instructions**: guidance for this agent on every project; project
  rules still apply on top.

`ctrl+s` saves, `ctrl+r` resets the agent to its defaults, and `esc` cancels.
Cards on the Agents screen summarise what's configured (model, effort, custom
binary, instructions).

### Project agent settings

Set these when you create a project (`n`), or later: select a project in the
sidebar and press `e` to set:

- **Source location**: the folder holding the project's code, where the
  agent works. Type a path (`~` means your home folder) or press `ctrl+o` to
  browse: type to filter, `enter`/`→` opens a folder, `←` goes up, `~` jumps
  home, and `ctrl+s` chooses the folder you're in. Git repositories are
  marked, and folders starting with a dot show when you type a dot.
- **Agent access**: **Full access** (the default) or **Guarded**, switched
  with `←`/`→` or `space`. See [Agent access](#agent-access) below.
- **Agent session**: **Separate session** (the default) or **Same session**,
  switched with `←`/`→` or `space`. See [Agent sessions](#agent-sessions)
  below.
- **Agent rules**: instructions the agent must follow on the project's tasks,
  for example "Run `go test ./...` before finishing" or "Never push to main".

`tab` switches fields, `ctrl+s` saves, `esc` cancels.

### Assigning an agent

Select a task and press `A`, then choose **Claude Code** or **Codex** (agents
that aren't installed are greyed out). An agent only works on a started task:
on a task that isn't in progress yet it is queued (`◇` in the list), so you can
still edit the task first. Start the task with `s` (or **Start task** in the
desktop app) to hand it over. `A` on a queued task can switch or unassign the
agent.

Once started, the agent works in the background, in the project's source
folder, with the task's title, notes, checklist and the project's rules as its
instructions. The task's attachments are listed in the instructions with
where to read them, so you can hand an agent a spec, a screenshot or a log
file. It keeps working if you quit tickbox.

- The list marks the task `◇` while the agent is queued, `⟳` while it works,
  `◆` when it's ready for review, and `✗` if it failed.
- The detail pane shows the agent's status and, once it finishes, its summary
  of what it changed. Review the work yourself, then mark the task done.
- `L` shows the agent's log live. `A` on a working task stops the agent.
  The log is syntax highlighted in both apps: tickbox's notes, tool calls and
  shell commands, errors and warnings, diffs and code each get their own
  colour, and bulky tool output is dimmed so the agent's own words stand out.
- If an agent is stopped, or interrupted (it crashed, or the computer
  restarted), `A` offers **Resume**: the agent continues its earlier session,
  with everything it had already read and done, and picks up where it left off
  instead of starting over. The desktop app has a **Resume** button in the
  task's agent section. Choosing the agent itself starts over from scratch.
- Agents tick checklist items as they go, through the MCP server below.
- A task and its agent run together. The task's timer runs while its agent
  works, and stops when the agent stops for any reason. Stopping the task
  (`s`) stops its agent; starting it again resumes the agent where it left
  off. An agent that finishes with every checklist item ticked marks the task
  done.

You can also pick an agent in the task form, when adding or editing a task:
the **Agent** field lists the installed agents (`←`/`→` to choose, **None** by
default). Saving queues the chosen agent until the task is started, or starts
it right away if the task is already in progress; choosing **None** drops a
queued agent. While an agent is working on the task the field shows it
instead; stop it with `A` first.

### Answering agents

Agents work on their own, but when one needs you (a decision only you can
make, a choice between options, or your approval before something risky) it
asks through tickbox's `ask_user` MCP tool and waits for your answer:

- You get a sound and an OS notification naming the agent and the task.
- The list marks the task `?` (**needs you** in the desktop app), Home shows
  the question in place of the task's description, and the detail pane shows
  it with its options.
- Press `A` on the task to answer: `↑`/`↓` and `enter` pick an option, `1`–`9`
  pick one directly, and typing writes an answer of your own. For approvals,
  `y` allows and `n` denies. `ctrl+x` switches to stopping the agent instead,
  `esc` closes without answering.
- In the desktop app the question appears in the task's agent section and the
  Task details screen, with a button per option, **Allow**/**Deny** for
  approvals, and a box to type your own answer.

The agent carries on as soon as you answer; the question and your answer are
written to its log. A question waits up to a day; if the agent stops first,
the question is withdrawn. Agents you run yourself with the tickbox MCP server
can use `ask_user` too, by passing the task's `task_id`.

### Talking with an agent

Before handing a task over, you can talk it through with an agent: plan the
approach, ask what is unclear, or have it break the work into steps. The
conversation lives in the task details screen.

- In the terminal, press `c` on a task (in a list or its details screen) to
  open the conversation in the right column and start typing. `enter` sends,
  `alt+enter` adds a new line, `ctrl+x` stops a reply, and `esc` stops typing.
  When you aren't typing, `c` writes again, `C` goes back to the agent stream and
  `ctrl+n` (pressed twice) clears the conversation to start over.
- In the desktop app, open the **Conversation** tab of the Task details screen
  (or press `c`). Pick the agent for a new conversation, then send with
  `Enter` (`Shift`+`Enter` for a new line). Replies render as Markdown, and
  while the agent works you see what it is doing (for example *Reading
  auth.go*) with a **Stop** button. **New conversation** starts over.

The agent answers in read-only mode from the project's source folder: it can
read files and run commands that don't change anything, but can't edit files
(Claude Code runs without its edit tools or write approvals; Codex runs in its
`read-only` sandbox). It can still update the task through tickbox, for
example adding the subtasks you agreed on when you ask for it. Each message
continues the same agent session, so it remembers the conversation. Talking
doesn't start the task or its timer, and replies keep coming if you close the
app. When you later assign an agent to the task, its prompt includes the
conversation, so it follows what you agreed.

### The assistant

The assistant is a chat with Claude Code or Codex that isn't tied to a task:
ask what to work on today, what your agents did, turn an idea into tasks, or
anything else. Press `ctrl+g` from any screen, in both apps, to open or close
it.

- In the terminal it opens as a panel over the current screen, ready to type.
  `enter` sends, `alt+enter` adds a new line, `pgup`/`pgdn` scroll, `ctrl+x`
  stops a reply, `ctrl+n` (pressed twice) starts a new chat and `esc` closes it.
- In the desktop app, click **Ask AI** in the top bar (or press `Ctrl+G`). The
  chat floats over whatever screen you are on, so you can keep working while
  it replies; a dot on **Ask AI** shows a reply is on its way while it is
  closed. `Esc` closes it and **New chat** starts over.

Like a task's conversation, the assistant is read-only: it starts in your home
folder and can read files to answer, but doesn't change them. Through tickbox's
MCP tools it sees your projects and tasks, and creates or changes tasks only
when you ask it to. There is one assistant chat, shared by both apps; it
continues the same agent session until you start a new chat.

### Agent skills

Point the agent at skills you have installed, such as a `frontend-engineer`
skill for a UI task. tickbox finds skills (folders with a `SKILL.md`) in
`~/.claude/skills`, `~/.agents/skills` and `~/.codex/skills`, and in the
project's own `.claude/skills`, `.agents/skills` and `.codex/skills`.

- In the task form, the **Skills** field (next to Tags) opens a filterable
  checklist with `enter`: `↑`/`↓` choose, `enter`/`space` toggle, `esc` done;
  `⌫` on the field removes the last skill. Type a name that isn't listed and
  press `enter` to add it anyway.
- In the **Assign an agent** dialog (`A`), press `s` to pick skills before
  choosing the agent; they are saved on the task.
- The desktop app has a **Skills** box with suggestions in the task form and
  the assign dialog.

The agent's instructions list the picked skills with their description and
where their `SKILL.md` is, and tell it to load and follow them (with Claude
Code's Skill tool, or by reading the file). The task details show the picked
skills, and the MCP `create_task` tool accepts `skills` too.

Agents work on tasks in parallel, one agent per task: start several tasks of
the same project and each gets its own agent. They share the project's folder,
so each agent is told to leave the others' changes alone and to commit only its
own files. The project needs a source location first (press `e` on it in the
sidebar).

### Agent access

> [!WARNING]
> **Agents run with full access by default.** They get no permission prompts
> and no sandbox, so they can run any command and change any file your user
> account can, inside or outside the project's folder. Only assign agents to
> tasks and projects you trust them with, and review their work.

Each project chooses how much its agents may do unasked, in its agent settings
(`e` on the project in the sidebar):

- **Full access** (default), so agents can finish tasks without getting stuck
  on a refused action:
  - **Claude Code**: `claude -p --permission-mode bypassPermissions`.
  - **Codex**: `codex exec --dangerously-bypass-approvals-and-sandbox`.
- **Guarded**: agents work on their own but risky actions need your say:
  - **Claude Code**: `claude -p --permission-mode auto`. A safety check
    approves routine edits and commands; the ones it would ask about come to
    you as approval requests (Allow/Deny), through
    `--permission-prompt-tool mcp__tickbox__approve_action`.
  - **Codex**: `codex exec --approve-for-me`. Commands run in Codex's
    workspace-write sandbox, limited to the folder.

The agent picker and the task form's **Agent** field warn when the agent
will get full access, and the agent's log records which level it ran with.

### Agent sessions

> [!NOTE]
> **Session separation is enabled by default.** Each task executes in its own
> separate agent session to avoid context poisoning across tasks.

Each project chooses how its agents manage sessions across tasks, in its agent
settings (`e` on the project in the sidebar):

- **Separate session** (default): every task starts a fresh agent session
  with clean context, preventing instructions or decisions from earlier tasks
  from leaking into or poisoning later ones. Stopped or interrupted tasks still
  resume their own session where they left off.
- **Same session**: tasks in the same project reuse one shared session per
  agent (`claude --resume` / `codex exec resume`), keeping earlier conversation
  context and decisions across sequential tasks (context can accumulate or
  drift over time). If another run for the same agent is already active in the
  project, TickBox starts a separate session for the concurrent task to avoid
  corrupting the live session.

The agent settings dialog, the Agents screen, the agent picker, the task form,
the start toast and the agent log all show the active session mode.

Logs are kept in `agent-logs/` next to the database.

### MCP server

`tickbox mcp` serves your tasks to agents over the
[Model Context Protocol](https://modelcontextprotocol.io) on stdin/stdout. It
uses the same database as the app (`--db` picks another one). Register it once:

```sh
claude mcp add --scope user tickbox -- tickbox mcp   # Claude Code
codex mcp add tickbox -- tickbox mcp                 # Codex
```

Then ask the agent things like "work on tickbox task 12" or "what's open in
the Work project?". The server provides these tools:

| Tool | What it does |
| --- | --- |
| `list_projects` | Projects with open task counts, source folders and whether they have rules |
| `get_project` | One project, including its agent rules |
| `list_tasks` | Tasks by project, status, tag or search words (open ones by default) |
| `get_task` | A task's notes, subtasks and tags, plus its project's source folder and rules |
| `create_task` | Add a task (natural-language due dates, `- [ ]` lines become subtasks) |
| `set_task_status` | Set `todo`, `in_progress` or `done` |
| `append_task_note` | Add text to the end of a task's notes, e.g. a summary of the work |
| `add_subtask` / `set_subtask_done` | Add or tick checklist items (the last tick marks the task done) |
| `read_attachment` | Read a file attached to a task: text as text, pictures as images |

The server tells agents to read the task first, work inside the source
folder, follow the agent rules, mark the task in progress, tick subtasks as
they go, and leave a summary note. Agents only mark a task done if your rules
allow it.

A running tickbox shows changes made by agents (or by another tickbox on the
same database) within about a second, keeping your current selection. If a
dialog is open, the update waits until it closes.

## Desktop app

`tickbox-gui` is tickbox in a window, for when you'd rather use a mouse. It
reads and writes the same database as the terminal app, so you can use either
or both: changes made in one, or by an agent, show up in the other within a
second.

It does everything the terminal app does: the views and sidebar, search, tag
filter and sorting, adding and editing tasks (with a calendar for due dates),
subtasks, priorities, moving and undo, attachments (drop files on a task, or
press `f` / **Attach** to choose them; click one to preview it), the timer and time report, project
agent settings (with a folder picker), and assigning agents and following
their logs. Right-click a task, project or tag for its actions. The keyboard
shortcuts are the terminal app's (press `?` for the list), and it follows your
system's light or dark theme. The **⋯** menu in the top right holds the rest: undo,
new project, the time report, theme, sound, notifications and shortcuts.

**Install:** download the `tickbox-gui` archive for your platform from the
[latest release](https://github.com/fadyelgendy/tickbox/releases/latest) and
unpack it.

- **Linux** needs WebKitGTK 4.1 (`webkit2gtk-4.1` on Arch,
  `libwebkit2gtk-4.1-0` on Debian and Ubuntu, `webkit2gtk4.1` on Fedora). To
  add it to your app launcher:

  ```sh
  install -Dm755 tickbox-gui ~/.local/bin/tickbox-gui
  install -Dm644 packaging/linux/tickbox.desktop ~/.local/share/applications/tickbox.desktop
  install -Dm644 packaging/linux/tickbox.svg ~/.local/share/icons/hicolor/scalable/apps/tickbox.svg
  ```

- **Windows**: run `tickbox-gui_Windows_x86_64.msi`. It installs for your
  user only (no administrator rights needed), adds tickbox to the Start menu,
  and can be uninstalled from Settings → Apps; a newer installer upgrades it in
  place. The installer isn't code-signed yet, so SmartScreen may warn the
  first time: choose "More info", then "Run anyway". It uses the WebView2
  runtime that ships with Windows 10 and 11. The `tickbox-gui` zip has the
  bare program if you'd rather not install it.
- **macOS**: install it with Homebrew, which also takes care of macOS's
  download flag:

  ```sh
  brew install --cask fadyelgendy/tap/tickbox-desktop
  ```

  Or download `tickbox-gui_macOS.zip`, which holds `tickbox.app` for
  both Apple Silicon and Intel Macs (macOS 12 or later). Unzip it and drag
  `tickbox.app` to Applications. The app isn't notarized by Apple yet, so the
  first time macOS will refuse to open it. Clear the download flag once, then
  open it as usual:

  ```sh
  xattr -dr com.apple.quarantine /Applications/tickbox.app
  ```

  The app finds agent CLIs such as `claude` on the `PATH` your login shell
  sets up, even when opened from Finder or the Dock.

`tickbox-gui --db path` opens another database, like `tickbox --db`.

## Screens

The main screen has a header with live view tabs, a project/tag sidebar, grouped
task list, task detail pane, status line, and contextual help line.

At least 100 columns shows the detail pane; at least 70 columns shows the
sidebar. The add/edit form is a centered modal, and `?` opens a keyboard shortcut
overlay.

## Development

```sh
make test
make lint
make build
```

The desktop app is a [Wails](https://wails.io) window (`cmd/tickbox-gui`,
`internal/gui`) with a Svelte frontend in `internal/gui/frontend`. Its Go
service reuses the store and agent packages. The built frontend is committed,
so building the app needs only Go:

```sh
make gui          # builds ./tickbox-gui (Linux: -tags purego,gtk3, no C compiler)
make gui-frontend # rebuilds the frontend after changing it (needs pnpm)
make gui-bindings # regenerates the TypeScript bindings after changing the service (needs wails3)
```

Plain `go build ./...` and `go test ./...` skip the window itself, so they
work without WebKit installed.

Migrations are embedded in `internal/store/migrations` and applied at startup.
Tests use temporary SQLite databases and directly exercise Bubble Tea model
updates for add, toggle, delete, undo, filtering, and responsive layout flows.

## Releases

A GoReleaser configuration is included for macOS, Linux, and Windows archives,
the macOS `tickbox.app` zip and the Windows installer. The installer is built
with `wixl` from msitools (`pacman -S msitools`, `apt install wixl`). Run:

```sh
goreleaser release --snapshot --clean
```

## License

[MIT](LICENSE) © 2026 Fady G Andrawes
