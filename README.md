# and-plugin-DeltaX — DeltaX

**English** · [Türkçe](README.tr.md)

Set up private groups for [AND](https://github.com/AND-community/AND) and develop projects with their
own version control system. Code and project history travel only between the members who make up the
group, completely outside the central forum/chat network, end-to-end encrypted — the group's **own
private network**.

---

## Overview

`and-plugin-DeltaX` has three layers:

1. **Groups** — private communities of members invited by the founder, sharing a randomly generated AES-256 secret (`Sir`).
2. **Projects** — inside every group, a content-addressed (blob/tree/commit based) version control repository (with branches, commits, log, diff and three-way merge).
3. **Synchronisation** — over AND's DM (`/and/dm/1.0.0`) and file transfer (`/and/file/2.0.0`) protocols, strictly peer-to-peer, with packets encrypted with the group secret. No data ever touches the forum, the GossipSub chat channels or any other central component.

At startup the plugin also reads AND's active theme with `GET /api/v1/theme` (e.g. a theme chosen
in Settings or applied by a theme plugin) and sets its own colours to match — so it opens in the
same colour scheme as the main application.

---

## Installation

DeltaX lives in its own repository; it is cloned into the `Eklentiler/` folder of the
[AND](https://github.com/AND-community/AND) repository and built from AND's root directory:

```bash
git clone https://github.com/AND-community/DeltaX.git Eklentiler/DeltaX
go build -o Eklentiler/DeltaX/and-plugin-DeltaX ./Eklentiler/DeltaX

# Windows
go build -o Eklentiler/DeltaX/and-plugin-DeltaX.exe ./Eklentiler/DeltaX
```

AND discovers `Eklentiler/DeltaX/plugin.json` next to its own binary together with the binary above.

AND's Android and iOS apps can't start a plugin binary, so they build DeltaX into their own process:
with DeltaX cloned as above, AND's mobile build adds the `deltax` build tag
(`gomobile bind -tags deltax ./mobile`). See On the phone.

---

## Usage

Choose **DeltaX** in AND's main menu. The plugin opens in AND's interface language (Turkish,
English, German, Spanish, French or Russian).

### Appearance

DeltaX uses the same visual language as AND itself: a full-screen frame, a breadcrumb at the top of
every screen showing where you are (`DeltaX › Group › Project › Log`), on the right the active branch
(`⎇ ana` — "ana" is the default branch name — with `●` if there are uncommitted changes) or the number
of members online, lists with a selection bar, and the screen's shortcuts at the bottom. Long lists
show as much as fits on the screen ("↑ 3 more"). The colours come from the theme selected in AND.

### Main menu

| Key | Action |
|-----|--------|
| `↑/↓`, `j/k` | Move |
| `enter` | Select |
| `q`/`esc` | Quit |

Options: **My groups**, **Create New Group**, **Invitations**, **Explore** (public repositories, see Public repositories and Explore), **Identity Details**, **Encrypted mirror** (hosting other groups' encrypted packets, see Encrypted mirror), **Quit**.
On a wide terminal a summary sits on the right: the number of groups, your group mates who are
online, pending invitations and the **latest commits** across all projects.

### Shortcut help, progress indicator and confirmation dialogs

- **`?` — shortcuts**: on most list/menu screens (except screens with text input), pressing `?` opens all of that screen's shortcuts in a large, readable box; any key closes it.
- **Real progress indicator**: operations that run in the background, such as Commit/Push/Pull/Merge/Export, are shown with a spinning indicator instead of static text — you can see that the operation hasn't frozen.
- **Confirmation dialogs**: like leaving or closing a group, **switching branches** and **merging** also use the same dialog that asks for confirmation with `y`/`n`. Both change only **tracked** files; untracked and ignored files (`.git`, build output…) are left alone. A switch that would lose an uncommitted change is refused — as in git — and the files in the way are listed. (Exception: deleting a single file on the Files screen still uses the quick "press d twice" pattern — a modal dialog would only slow down a low-risk, frequent operation.)
- **Search in My groups**: `/` filters live by group name or founder name (the same pattern as the search on the Log screen); `esc` leaves the search.

### Group flow

1. **Create New Group** — enter the group name; a random group key is generated.
2. In the group panel, invite a member by Peer ID with `i` (the founder or an admin can invite). The screen suggests the **AND nodes** that are connected right now and not yet in the group; selecting one with `↑/↓` writes its Peer ID into the box. If the person is offline, AND keeps the invitation in its outbox and delivers it when they connect (for up to 7 days).
3. The invited person accepts with `a` (or rejects with `r`) on the **Invitations** screen — the answer is sent back to the inviter automatically and the current member list is re-broadcast to everyone in the group, so everyone's list converges. Even if the inviter has closed DeltaX at that moment, the answer isn't lost: it is processed on the next start.
4. Create a new project in the group panel with `n`. To bring an existing code folder into the project, also enter the folder's full path (`tab` moves to the second field); if you leave it empty, the project works in DeltaX's own folder.

### Appoint an admin (backup founder)

In the group panel the founder can make a member an **admin** with `y` (or remove the role). Admins
can invite members and close the group just like the founder — so the group isn't left without
anyone in charge if the founder loses their device or access. Only the real founder can appoint or
remove admins; an admin can't pass this right on.

### Leaving / closing a group

Press `x` in the group panel, then confirm with `y`:

- **If you are a regular member** → *Leave Group*: the founder and all admins are notified (whoever is reachable removes you from the list and re-broadcasts the current list); the group's local record is deleted on your side.
- **If you are the founder or an admin** → *Close Group*: all members are notified that the group was dissolved, and on the receiving side the group disappears from their lists automatically; the group's local record is deleted for everyone.

In both cases **your project files stay on disk** — no local work is deleted, only the group/roster
itself is removed. `n` cancels.

### Automatic sync (2.17.0)

When members connect to each other, their projects sync by themselves; there is no need to push or pull:

- **Projects show up.** Online members announce the group's projects to each other; a project you don't have appears in the group panel and its commits are pulled.
- **New commits arrive.** When a member commits, online members are told (at once from the interface; within a few seconds for merges, reverts and amends; within a minute from the command line) and their DeltaX pulls the commit. If your branch is behind and the affected files have no uncommitted changes, it is fast-forwarded; otherwise, or if the group's signing rule or branch protection doesn't allow it, the tip waits in **Remote Branches**.
- **Content is downloaded once.** If several members announce the same commit, the packet is requested from only one of them; if no answer comes within a minute, from the next. At most four projects are awaited at a time and the rest follow in turn. A commit announced by a member who is offline is requested when they connect.
- **To sync right away**, the **Sync** button in the group view asks online members for their lists again.

### Encrypted mirror

A push needs both sides online: a member who is offline when you push gets the change only when you
are both online again. An **encrypted mirror** fills that gap. It is an always-on DeltaX (your own
server, a friend's computer) that keeps the group's encrypted packets and hands them to members who
come online later. It never gets the group key, so it can't read anything it stores.

- **Adding a mirror (founder or admin):** press `a` in the group panel (**Encrypted mirrors**), then `n`, and enter the Peer ID of the always-on node; AND nodes connected right now are suggested. On the desktop: **Add mirror** in the group view's Encrypted mirrors section. The node's owner sees the request under Main menu › **Encrypted mirror** (on the desktop, on the start view) and accepts it with `y` or declines it with `n`. Once accepted, the mirror is added to the group and reaches the members with the member list. A member can't be a mirror (members already have everything), and neither can you.
- **Leaving changes on it:** pushing to everyone (`a` on the Push screen, **Push to everyone online** on the desktop) also leaves the change on the group's mirrors, even when no member is online. If a mirror can't be reached at that moment, the change is left as soon as it connects. New issue, pull request and release events are left on the mirrors automatically.
- **Getting changes from it:** every 5 minutes, whenever AND's background scheduler wakes DeltaX, and on demand with `e` (**Sync**), each member asks the mirror for the packets it hasn't seen yet. A received branch tip appears on the **Remote Branches** screen like any member's push; issues, pull requests and releases arrive as usual.
- **Status and space:** the Encrypted mirrors screen shows each mirror's state (synced, offline, full, not hosting the group), the space it uses and pushes still waiting for it. A mirror keeps at most 2 GB per group. `r` (**Reset**) asks it to delete everything it stores for the group, and members automatically leave what they have again; `x` (**Remove**) takes it out of the group and asks it to delete the group's packets.
- **Running a mirror:** Main menu › **Encrypted mirror** lists incoming requests and the groups this node hosts, with the space each uses; `x` stops hosting a group, deletes what it stores and tells the group's admins. DeltaX asks for AND's `background` permission so that the desktop AND keeps it running and wakes it every 5 minutes even when its window is closed.

What a mirror can see: the group's ID and name, the members' Peer IDs and names, and each packet's
size, time and uploader. Project names, branches, commits, files, issues and everything else stay
inside the encrypted packets.

### Project panel

The top of the panel shows the project's status: the active branch, the last commit (message,
author, when), changes in the working folder (`~2 changed  +1 new`), members online and remote tips
that carry unmerged commits. Every action has a shortcut that works directly, without selecting it
in the list.

| Key | Action | Description |
|-----|-------|----------|
| `d` | Changes | Uncommitted files; `enter` shows the diff, `g` reverts the change (the file goes back to its state in the last commit, a new file is deleted; asks for confirmation), `space` stages or unstages the file, `c` commits, `s` stashes the changes, `p` brings back the latest stash; during a merge `z` opens the conflict resolver for a conflicting file |
| `c` | Commit | Take a snapshot, write a message and create a new commit; the screen shows what will be committed |
| `l` | Log | Commits on the active branch; `/` searches by message/author/hash, `d` shows another branch's log, `v` draws the branch graph, `enter` shows the **commit details** (`g` browses the files at that commit, `u` applies a commit from another branch to the active branch — cherry-pick) |
| `g` | Code | Browse the committed files of a branch, tag or commit (see Code browser) |
| `b` | Branches | Lists the branches with their last commits; `enter` switches to a branch, `n` creates a branch, `d` deletes a branch (the active branch can't be deleted; its commits stay in the history), `p` sets the branch's protection (see Branch protection) |
| `p` | Push | Send new commits as an encrypted packet to one member or (`a`) to everyone online; the last commit each member knows is shown |
| `m` | Remote Branches (Merge) | Tips received from members, with **how many new commits** each has or whether it is "up to date"; `enter` merges three-way; in a clone, `g` updates from the source |
| `u` | Request Pull from Member | Ask one member or (`a`) everyone online to send their changes |
| `s` | Issues | The project's bug reports and requests: `n` opens one, `enter` shows it with its comments, `y` comments, `x` closes or reopens it (see Issues) |
| `i` | Pull Requests | Get a branch reviewed and merged: `n` opens a request, `enter` shows its commits, changed files and comments, `f` the whole diff, `o` approves, `b` merges into the active branch, `x` closes or reopens (see Pull requests) |
| `v` | Releases | Publish a release for a tag with notes; `enter` shows its notes and commits since the previous release, `a` writes the source code as a .zip, `g` browses it, `e` edits, `x` deletes (see Releases) |
| `a` | Activity | Contributors, commits per week over the last 12 weeks and a feed of recent commits, issues, pull requests and releases (see Activity) |
| `f` | Files (Edit) | Create/edit/delete files without leaving AND (built-in text editor) |
| `o` | Open Working Folder | Open the folder with the project's files in the system file manager |
| `w` | Change Working Folder | Link the project to a folder of your choice (see Working folder) |
| `e` | Export (.zip) | Pack the project's whole history (objects + working folder) into a single .zip |
| `y` | Visibility (Public repository) | Publish the project to the public catalog, update its description and topics, or hide it; in a clone, `ctrl+r` turns mirroring on or off (see Public repositories and Explore) |

**Commit details** (`enter` in the Log): the commit's full ID, author, date, its parent commits (two
for a merge commit), the message and the files it changed. `enter` on a file shows what changed in it
in that commit; `b` creates a new branch from this commit (to go back to an older version and
continue from there); `r` (**Revert** on the desktop) creates a new commit that undoes the commit's
change (git revert — the history is not rewritten; asks for confirmation); `t` (**Tag**) puts a tag (e.g. `v1.0`) on the commit. Tags show next to the commit in the Log and travel to group members with pushes; the receiver takes a tag unless it already has one with the same name.

**Diffs** of long files show only the changed places and three lines around them; the unchanged parts
in between are folded as "⋯ 42 lines unchanged". The numbers of added and deleted lines are shown at
the top.

### Rich project page (desktop)

On AND's desktop (UI protocol 4 or later) a project opens as a rich page laid out like a
code-hosting site: the group and project name, the project's `and://` address with a copy button, and
the tabs **Code**, **Changes**, **History**, **Issues**, **Pull requests**, **Releases**, **Activity**
and **Settings** (the tabs show the number of changes, open issues and pull requests, and releases).

- **Code**: pick a branch or tag, walk the folders, see the last commit that changed each entry and
  the folder's README rendered as Markdown. A file opens with line numbers and syntax highlighting
  (Go, JavaScript/TypeScript, Python, Rust, C/C++, C#, Java, Kotlin, Swift, PHP, Ruby, Lua, Dart,
  shell, PowerShell, SQL, HTML, CSS, JSON, YAML, TOML, Markdown and more).
- **History**: the graph of every branch and tag (the newest 400 commits; signed commits are marked)
  and, for a commit, its message, signature, parents and changed files. A file's diff is shown side
  by side or unified, with long unchanged stretches folded.
- **Changes**: the uncommitted files (new, changed, deleted, and conflicts during a merge) beside the
  selected file's diff against the last commit. Stage or unstage a file, revert it, take the remote
  version of a conflicted file or resolve its conflicts region by region, write the message and commit,
  stash the changes or bring the stash back.
- **Issues** and **Pull requests**: open and closed lists with search and filters (label, assigned to
  me, opened by me). An issue or request shows its timeline — comments and events with their
  signatures — a comment box, close and reopen, and labels and assignees in the side panel. A pull
  request also has **Commits** and **Changed files**: the diff against the target branch, where
  clicking a line number writes a line comment (comments on an earlier state of the request are listed
  apart), and a merge box (approve, switch to the target branch, merge).
- **Releases**: release cards with Markdown notes, tag, commit, the source code .zip, browsing the
  release's files, edit and delete; a release's own page lists the commits since the previous one.
- **Activity**: a heatmap of commits per day over the last year, the contributors and recent activity.
- **Settings**: the project's address and how to clone it with git (see Git bridge).

Opening a new issue, pull request or release, and confirmations such as switching branches, use
AND's dialogs over the page.

The **Classic view** button in the toolbar switches the project to AND's components (**Rich view**
switches back); menus, dialogs and the other screens always use AND's components. The page runs in
AND's sandbox: it has no network access and reads the project only through DeltaX. Its files are
embedded in the plugin and written next to it, to `assets/ui`, when DeltaX starts (a folder there
that DeltaX didn't write, e.g. a development copy, is left alone); on the phone they are written to
`DeltaX/arayuz/assets/ui` in AND's data folder.

### On the phone (Android, iOS)

AND's mobile app runs DeltaX inside its own process, like its other official plugins; install it under
Settings › Plugins › Official plugins. Groups, projects, the rich project page, issues, pull requests
(reviewing, commenting, approving, merging), releases, the code browser, pushing and pulling work as on
the desktop, and records are signed with the same identity. What's different:

- **No folders of your own.** Projects live in DeltaX's own folder in AND's data; opening, changing or
  exporting a project's folder, and writing a release's source `.zip`, are not offered.
- **Checks don't run on the phone.** A phone has no compilers, and a project's commands don't need to
  run there: a pull request shows the signed results of the members who ran them on the desktop.
- **Its own translations.** DeltaX's texts are translated from its own dictionary, so in the shared
  process they don't change AND's or other plugins' texts (DeltaX's "Gönder" is "Push", the
  chat's stays "Send").

If AND's identity isn't available yet when DeltaX starts, DeltaX doesn't open without one: it shows the
reason and a **Try again** button; once it has one, the rich page opens too.

The rich page fits the phone: a narrow screen gets a compact header (the project address is a copy
button; the full address is under Settings), diffs are always unified, code lines wrap, the file list
shows names without the commit message column, and buttons and rows are sized for fingers. Text fields
use a 16 px font, so iOS doesn't zoom in when you start typing.

### Your own devices (2.16.0)

When the same AND account is open on several devices (for example a computer and a phone, added with
AND's **Settings › Account › Add device**), DeltaX keeps them in step by itself while they are on the
same network: groups (with their keys), leaving a group, projects with all their branches, tags,
issues, pull requests and releases, and the tips that came from members. A member's push reaches only
one of your devices; the others get it from there. It needs an AND that offers plugin API 6; with an
older AND the feature stays hidden.

- **Branches follow like remote-tracking branches.** If your branch is behind the other device's, it is
  fast-forwarded (the active branch together with its working folder); if both have new commits, the
  other device's tip appears in Remote Branches as "<device> (your device)/<branch>" and you merge it
  like a member's. A fast-forward that would overwrite uncommitted changes, or that the group's
  signing rule or branch protection doesn't allow, isn't done: the tip waits in Remote Branches.
- **New and deleted branches.** A branch opened on one device is opened on the others; a branch deleted
  on one device is deleted on the others too if it hasn't moved there since, and a branch you deleted
  isn't brought back.
- **Groups.** The most recently changed copy of a group wins; leaving or closing a group on one device
  removes it from the others, unless you joined it again there afterwards.
- **Seeing it.** The home screen's **My devices** card lists your devices, whether they are online and
  when they last synced, with a **Sync now** button; in the terminal the main menu's summary has a
  Devices line and **e** syncs now.

### Signed commits

Every commit is signed with its author's AND identity: it carries the author's Peer ID and a signature
over its content. AND makes the signature (`sign` permission); since AND wraps the data with a domain
separator, this signature can never stand in for AND's own messages (forum, chat, moderation). No keys
need to be exchanged to verify it: the Peer ID contains the author's public key. The Log and the commit
details show the signature status:

- **✓ signed by ayşe** — the commit came from that peer and was not changed; the name comes from the
  group's member list ("not a group member" otherwise).
- **unsigned** — an older commit or one that could not be signed (old AND, permission not granted, AND
  not running for the command line).
- **✗ invalid signature** — the commit was altered or forged; marked with a ✗ badge in the history on
  the desktop.

Unsigned commits are not rejected (older DeltaX versions don't sign); they are only shown as such — unless
the group has the **signature rule** on. The founder or an admin turns it on with `s` in the group panel (a
button on the desktop); it travels with the member list. While it is on, a commit that can't be signed is
not created (stashes are exempt, they are never shared), merging a member's tip or a pull request is
refused if any incoming commit is unsigned or signed by someone outside the group, and unsigned issue,
comment and release events are neither written nor shown.

### Issues

Every project has an issue list, like GitHub's: bug reports and feature requests that the group's
members open, discuss and close. Press `s` in the project panel (the **Issues** tab on the desktop)
or use `deltax sorun`. An issue has a title, an optional description and a timeline of comments and
status changes; the list shows the open ones first.

- Every member can open issues and comment. **Closing and reopening** is up to whoever opened the
  issue, the group's founder and its admins.
- Issues, comments and status changes are immutable, content-addressed events signed with their
  author's AND identity (see Signed commits); the timeline shows the signature of every entry. A
  status change counts only if it is validly signed by someone allowed to make it, so nobody can close
  someone else's issue with a forged message — and DeltaX doesn't write a status change it can't sign.
- Events travel in the same encrypted packets as commits. What you write in DeltaX goes at once to
  the members who are online; the others get it with your next push or pull (every push also carries
  the events that member hasn't received yet). Issues written on the command line go out with the next
  push from DeltaX. Older DeltaX versions keep the events but don't show them.
- An issue's state is computed from its events in time order, so members who receive them in a
  different order see the same result.
- **Closing from a commit:** when a commit whose message says `düzeltir #a1b2c3` (also `kapatır`, `çözer`,
  `fixes`, `closes`, `resolves`; several numbers can follow: `düzeltir #a1b2, #c3d4`) reaches the default
  branch (`ana`), the issue is closed after the next commit or merge, and its timeline names the commit.
  Any group member can close an issue this way: every member checks in their own repository that the
  commit really mentions the issue. A pull request lists the issues it will close when merged.
- **Labels and assignees:** issues and pull requests can carry labels (`bug`, `ui`…) and be assigned to
  group members — `e` (labels) and `a` (assign/unassign yourself) in the terminal, the form under the card
  on the desktop, `deltax sorun etiket <no> bug, ui` and `deltax sorun ata <no> me, ayşe` on the command
  line (an empty value clears them). Any signed group member may change them; lists show them and can be
  filtered by label and "assigned to me" (`e`/`b` in the terminal, `--etiket`/`--bana` on the command line).
- **Notifications:** when a member's issue, pull request, comment, approval or release arrives, DeltaX says
  who did what (on the desktop also as AND's corner notification). Issues, pull requests and releases with
  activity you haven't seen get a **new** mark; the Issues, Pull requests and Releases tabs count them, and
  the project list in the group panel shows "N new". Opening one marks it seen; your own activity never
  counts as new. What you have seen is kept per project in `GORULEN.json`.

### Pull requests

To get a branch's work reviewed before it lands, open a pull request: press `i` in the project panel
(the **Pull requests** tab on the desktop) or run `deltax istek ac "title"` on that branch. A request
names a source and a target branch (by default the active branch into `ana`) and carries the source
branch's tip.

- The request and the source branch's commits go to the group members (to the online ones at once).
  Reviewers see the commits that aren't in the target branch, the changed files and each file's diff
  (`f` in the terminal shows the whole diff, `deltax istek fark` prints it in git's format); they can
  comment and **approve** (nobody can approve their own request; an unsigned request can't be approved,
  because its author can't be verified).
- **Line comments:** reviewers can comment on a line of a changed file — `l` in the terminal, the form
  under a file's diff on the desktop, `deltax istek yorum <no> --dosya <path> --satir <n> -m <text>`. The line
  refers to the file in the request's tip at that moment; the timeline quotes it, and the comments appear
  under that file's diff (also in `deltax istek fark`).
- **Merging** happens on the target branch: switch to it and press `b` (**Merge** on the desktop and on
  the rich page, `deltax istek birlestir` on the command line) and pick how the request goes in, like
  GitHub's merge button. DeltaX remembers the last choice while it runs.
  - **Create a merge commit** (the default): all of the request's commits reach the target through a
    merge commit, even when the target could be fast-forwarded. Its first parent is the target before
    the merge, so every member keeps seeing a merged request's commits and changed files. With
    conflicts, resolve them in Changes and commit; the request is marked merged then.
  - **Squash and merge** (`--sikistir`): the request's changes reach the target as a single commit; the
    request's own commits stay out of the target's history. The commit's message is the request's title
    and number followed by its commits' messages, so a "fixes #a1b2" in any of them still closes that
    issue. A member who pulls the commit before the merger's event arrives sees the request as merged
    too: the commit is recognized by its number and its contents.
  - **Fast-forward** (`--ileri`): the target moves to the request's tip and no new commit is created;
    only possible when the target has no commits the source lacks. Only the computer that did the
    fast-forward can show a merged request's commits and files later; elsewhere the request says its
    changes can't be shown instead of claiming it changes no files.

  A request that conflicts with the target can only be merged with a merge commit; to squash it, merge
  the target branch into the source branch, resolve the conflicts there and update the request. A
  request also counts as merged when its commits reach the target branch another way (e.g. a regular
  merge).
- When the author commits more on the source branch, the request moves to the new tip and earlier
  approvals are dropped: they don't cover the new commits.
- Like issues, every step is a signed event: approving and merging count only when validly signed by
  a group member, updating only when signed by the author.

### Checks

DeltaX Checks are DeltaX's own CI: a project lists its tests and linters in `.deltax/checks.json`,
any member runs them on their own computer against a pull request's tip, and the result is attached to
the request as a signed event, like GitHub's ✓/✗ status.

```json
{
  "version": 1,
  "checks": [
    { "name": "test", "run": "go test ./...", "timeout": "15m" },
    { "name": "lint", "run": ["go", "vet", "./..."], "dir": "tools" }
  ]
}
```

- `run` is a command line run through the system shell (`sh -c`, on Windows `cmd /c`) or a list of
  a program and its arguments run directly. `timeout` is between `1s` and `2h` (10 minutes by
  default) and `dir` is a folder inside the repository. At most 20 checks; unknown fields are ignored,
  so a newer checks.json still opens in this version (a `version` above 1 is refused).
- Press `c` on a pull request (**Run checks** on its desktop card, `deltax istek kontrol <no>` on the
  command line). The request's tip is written into a temporary folder — your working folder isn't
  touched — and the checks run there one after another; `c` again (**Stop checks**, Ctrl+C) stops them
  together with every process they started, and nothing is published.
- **Nothing runs without your approval.** A checks.json runs on your computer for the first time only
  after its commands are shown and you approve them (`y` in the terminal, the dialog on the desktop,
  `--guven`/`--trust` on the command line). The approval covers exactly that content, so you are asked
  again when a request changes its checks.json, and the dialog warns when someone else opened the
  request: the code that runs is theirs.
- The commands run as you, but without AND's plugin key (`AND_*` variables are removed); `CI=true` and
  `DELTAX_KONTROL=1` are set. Output stays on your computer: the request shows the last lines of a
  failed check under **Last run on this computer**, while the published event carries only each
  check's name, result and duration, the commit and your operating system.
- The request's badge — "✓ Checks passed (2)" or "✗ Checks failed: lint", with who ran them and when —
  counts only results for the request's current tip and each member's latest run there; if anyone's
  latest run failed, it says failed. The pull request lists (terminal, desktop and the rich page) show
  the same ✓/✗. After a new commit on the request the checks need to run again.
- Checks run from the request's own checks.json, so its author could weaken them. When a request
  changes `.deltax/checks.json`, its page warns reviewers to look at that diff before trusting the badge.
- A protected branch can require passing checks before a request is merged (see Branch protection).
- `deltax kontrol` runs the checks in the working folder without publishing anything and exits with a
  non-zero code when one fails, so it fits scripts and git hooks.

### Branch protection

The group's founder or an admin can protect a project's branch, like GitHub's branch protection rules:
`p` in Branches (the **Protection** button in the Branches tab on the desktop, or **Branch protection** in
the rich page's Settings tab). A protected branch can't be deleted and its history can't be rewritten (no
amending its last commit, no moving it to a commit that doesn't contain its current tip). On top of that,
the rule can say:

- **Changes come in only through pull requests:** nobody commits on the branch directly (commit, applying
  a commit from another branch, merging an ordinary branch); a commit enters it only as part of a pull
  request that targets the branch and isn't closed. A merge with conflicts can't be resolved on the
  branch: merge the target branch into the source branch, resolve the conflicts there and update the
  request.
- **Required approvals (0–10):** a request is merged only after that many group members approved it; the
  request shows "Required approvals: 1/2". Requiring approvals also requires pull requests.
- **Checks must pass** (`c` on the terminal screen): a request is merged only when the checks badge on its
  latest commit says passed — at least one member ran them there and nobody's latest run failed (see
  Checks). Requiring checks also requires pull requests.
- **Only commits signed by group members:** every commit that enters the branch must carry a valid
  signature of a group member (see Signed commits).

The rules travel with the member list, so every member gets them; each member enforces them on their own
computer when committing, merging, pulling a member's tip and receiving a push over the Git bridge (a
push to a protected branch is rejected as "protected branch"). When a member's tip arrives, every commit
on its first-parent line must come from an approved pull request (merged with a merge commit, squashed or
fast-forwarded; a squash commit's contents must be exactly its parent merged with the request's tip) or be
a clean automatic merge of two such lines; anything else is refused with the offending commit named — if the request's approvals haven't
arrived yet, pull first. With required checks, an arriving tip only needs one passing result on the
request's tip: a failing result that arrives later can't make commits that were already merged
unacceptable. A branch seen for the first time is accepted as it is. Older DeltaX versions and
the VS Code extension don't enforce the rules.

### Releases

Like GitHub's **Releases**, a release gives a tag a title and release notes: press `v` in the project
panel (the **Releases** tab on the desktop) or run `deltax surum yayinla v1.0`. If the tag doesn't exist
it is put on the chosen commit (by default the active branch's latest one). Leave the notes empty and
they are built from the commit messages since the previous release (the newest release that is an
ancestor). A release shows its notes and the commits since the previous release; **Source code (.zip)**
(`a`, `deltax surum arsiv`) writes the files of that commit as a zip archive to the export folder, and
**Browse this release** opens the code browser at it. `deltax arsiv [commit]` writes any commit the same
way (git's `archive`).

Releases are signed events like issues and travel with the packets together with their commits. Only
group members can publish; whoever published a release, the founder and the admins can edit (publish
the same tag again) or delete it — deleting a release keeps the tag and the commits.

### Activity

Like GitHub's **Insights**, the activity page (`a` in the project panel, the **Activity** tab on the desktop,
`deltax etkinlik` on the command line) sums up the project from the local repository: commits,
contributors, branches, tags, releases and open issues/pull requests; every contributor with their
commits, changed files and first/last commit (signed commits are counted by the author's Peer ID and
marked ✓, unsigned ones by name); commits per week over the last 12 weeks as a bar chart; and a feed of
recent commits, issue and pull request steps and releases. Only issue and pull request steps that
passed the signature/permission checks appear in the feed.

### Code browser

Like GitHub's **Code** tab, the code browser shows the project as it was committed, without touching
the working folder: press `g` in the project panel (the **Code** tab on the desktop). Folders come
first; next to every entry is the commit that last changed it (for a folder: any file under it) and
when. `enter` opens a folder or a file (with line numbers; binary and very large files are not shown),
`⌫` goes up, and the folder's README is shown below the list (on the desktop, on the right). `t` (the
branch/tag list or **Pick a commit…** on the desktop) switches to another branch, tag or commit —
e.g. `v1.0`, `ana~3`, `a1b2c3d`; **Browse at this commit** (`g`) in the commit details opens it at that
commit. On the command line `deltax agac [commit] [path]` lists a folder and `deltax goster
commit:path` prints a file, as with git.

On the desktop a `README.md` is shown formatted as Markdown (headings, lists, task lists, quotes, code
blocks, tables, links), and so are the texts and comments of issues and pull requests and release notes;
in the terminal they are shown as plain text.

In a file, `b` (**Blame** on the desktop) shows the commit, author and date that last changed each line.
On the desktop the History tab also has a branch picker, a **Graph** button and **Apply to active branch**
in the commit details.

**Search:** `/` in the code browser (the search box in the **Code** tab on the desktop) searches the
files of the commit being browsed — case-insensitive, file names included; binary files and files over
1 MB are skipped. Picking a result opens the file at the matching line. On the command line, `deltax ara
<text> [commit]` prints `path:line:text` like `git grep -n`; `-b` makes it case-sensitive, `-E` takes a
regular expression, and the exit code is 1 when nothing matches.

### Stashing

To put unfinished changes aside without committing them, press `s` under Changes (**Stash** on the
desktop) or run `deltax sakla`: the changes (new untracked files included, ignored ones not) are stashed
and the folder returns to the latest commit — git's `stash`. `p` (**Bring back stash**) or `deltax sakla
geri` applies the latest stash to the current latest commit with a three-way merge and drops it; on a
conflict the markers are written and the stash is kept. Stashes belong to no branch and are not pushed.

### Committing only some files

If nothing is staged, **Commit** records all changes. To commit only some files, **stage** them under
Changes with `space` (**Stage** on the desktop) or with `deltax ekle <path…>` (git's `add`): the commit
then adds only the staged files, with their content at the time they were staged, to the latest commit;
the other changes stay in the folder. Unstage with `space` / **Unstage** or `deltax cikar <path…>`.
`deltax kaydet -a` ignores the staging and commits everything. Staging works per file (not per line);
while anything is staged, branches can't be switched and merges and cherry-picks don't start.

### Working folder

The project's files live in the **working folder** (its path is shown in the project panel). Like a
git repository's folder, this can be **any folder you choose**: enter its path when you create the
project, or link it later with `w` (**Change Working Folder**). Edit the files there with your own
editor or with the plugin's **Files (Edit)** screen, then create a commit with **Commit**.

- If the folder you link is **empty**, the latest commit is checked out into it.
- If it **has files** (e.g. your existing code), nothing is touched: the files show up under Changes,
  and committing adds them to the project.
- If the old folder has uncommitted changes, the link is refused (they wouldn't move to the new
  folder); the old folder is never touched.
- Leave the path empty to move the project back to DeltaX's own folder
  (`AND_DATA_DIR/DeltaX/projeler/<id>/calisma`).
- The folder must be a full path; a drive root, your home folder itself, DeltaX's data folder and a
  folder that overlaps another project's folder can't be chosen.

No DeltaX file is ever written into your folder: the object store and the project data always stay in
AND's data folder. If the folder is also a git repository, its `.git` folder is always ignored.

### Ignoring files (.gitignore, .deltaxignore)

The **`.gitignore`**, **`.deltaxignore`** and (old name) **`.projeagignore`** files are read in this
order in every folder of the working folder; a later rule overrides an earlier one, and a rule file in a
subfolder overrides its parent's (its patterns are relative to its own folder, as in git). Untracked files
and folders that match their patterns are kept out of snapshots (Changes/Commit/Push) — e.g. build output
or `node_modules`. The syntax is `.gitignore`'s:

| Pattern | Meaning |
|---------|---------|
| `node_modules`, `*.log` | A pattern without a slash matches a file or folder name at any level |
| `/root.txt`, `src/secret.txt` | A slash at the start or in the middle matches the full path from the root |
| `build/` | A trailing slash: folders only |
| `**/tmp`, `docs/**/*.draft` | `**` is zero or more folders |
| `!important.log` | Re-includes what an earlier rule ignored (a file inside an ignored folder can't be re-included) |
| `# comment` | A comment; `\#` and `\!` escape the first character |

The rule files themselves are tracked normally, so the rules are shared among the group members too.
As in git, ignoring only applies to untracked files: a file that is already in the latest commit stays
tracked even if it later matches a rule (otherwise the next commit would delete it from the repository,
and from the members' folders when they pull). To stop tracking it, run `deltax izlemeyi-birak <path…>`
(`git rm --cached`): the next commit removes it from the repository and the file stays in your folder.
Ignored folders are never entered, which keeps status fast in large folders.

### Merge conflicts

Merging works line by line, as in git: if the two sides changed **different parts** of the same file,
it merges by itself; if both made the same change, it is written once. Only regions where the two sides
changed the same lines differently are written with these markers (`YEREL` means local, `UZAK` means
remote; lines both sides share at the start and end stay outside the markers):

```
<<<<<<< YEREL (ana)
(your version)
=======
(the remote version)
>>>>>>> UZAK (ayşe/ana)
```

- The same markers and flow apply to a conflicting **cherry-pick** (`deltax uygula`) and **revert**
  (`deltax tersine-cevir`); all three stay as a pending operation, each has an `--abort` option, and
  branches can't be switched while one is pending.
- Edit the file and remove the markers, or pick the sides in the resolver (below), then complete the
  merge with **Commit**. The commit message is prefilled ("Birleştirme: …"); while any file still has markers the commit is refused and the files
  are listed.
- During a merge the Changes screen marks the conflicting files; `u` (**Take remote** on the desktop)
  takes the remote version of the selected file, and `a` (**Abort merge**) gives up the merge: the files
  it changed return to the latest commit, untracked files stay.
- **Conflict resolver**: `z` on a conflicting file (**Resolve** on the desktop and on the rich page)
  shows its conflict regions one at a time, the local and the remote lines with up to three lines of
  context around them. For each region take the local side (`y`), the remote side (`u`) or both (`i`,
  local first; `x` clears the choice) and save with `enter`. Regions left unpicked keep their markers,
  so a file can be finished in several passes or by hand. Only the files the pending operation lists as
  conflicting are written, and if the file changed in the meantime (its number of regions differs)
  nothing is written. Binary files, files over 2 MiB and files whose markers were broken by hand can't
  be opened in the resolver: take one side, or fix them in an editor.
- **Binary or very large files** get no markers: the local version stays and the file is listed as
  conflicting; take the remote one if needed.
- If one side deleted a file and the other changed it, the changed version stays and the file is listed
  as conflicting.
- A merge commit without conflicts records the merged tree: untracked files in the working folder are
  not included.

### Public repositories and Explore

A project stays private to its group unless the group's founder or an admin makes it public. A
public project is listed in the **catalog** that every DeltaX shares over AND's plugin P2P channel;
**Explore** finds the repositories in it.

**Making a project public** (`y` in the project panel, **Visibility** in the desktop toolbar): write
an optional short description (at most 280 characters) and up to 8 topics (lowercase letters,
digits and hyphens, e.g. `go, p2p, cli`). The first publish asks for confirmation and spells out
what becomes public: the project's name, description and topics, the names and tips of its branches
and tags, and your Peer ID. Issues, pull requests, release notes and group chat stay in the group.
Check the history for passwords, keys and personal data before publishing. The listing is signed
with your AND identity and goes out at once to the DeltaX instances that are online; while you keep
DeltaX open it is re-signed by itself when the branches, tags or name change, and re-broadcast every
six hours so that newcomers see it. **Hide** (`ctrl+x` on the screen) publishes a signed removal:
the repository leaves every catalog that receives it. Copies already cloned by others remain —
hiding is not a recall. A project is published once: if another admin of the group already made it
public, that person manages the listing.

**Explore** (main menu, or the **Explore** card on the desktop home screen): the public repositories
your DeltaX knows about, with language, stars, owner, last activity and description. `/` searches
name, description, language, topics and owner name; `konu:go` (or `topic:go`) matches topics only.
`s` switches the order (recent activity, stars, name), `r` asks online peers for listings you are
missing. `enter` (selecting a row on the desktop) shows the details: owner, description, topics,
language, default branch, branches and tags, last commit, stars, mirrors and forks, the repository
it was forked from, and the owner's Peer ID and repository ID (copy buttons on the desktop). `g`
(**Hide author**) removes all of an author's repositories from your catalog and stops accepting new
ones; `h` in the list undoes it.

Names and descriptions are the owner's own claims, so the owner is always shown with a short Peer
ID; if the owner is in one of your groups, the name you know from the group is shown with a ✓ and
a **group member** badge. Nobody can appear under someone else's Peer ID: every listing is signed
by its owner, and peers that relay it can't change it.

**Stars and forks.** `y` (**Star** in the details on the desktop) stars a repository or removes your
star; the details say when you starred it. A star is a listing signed with your AND identity, so it
is counted the same way on every DeltaX and nobody can star in your name; removing it is a signed
listing too, which an old copy of the star can't override. `f` in the list (the **Starred** filter
on the desktop) shows only the repositories you starred. A repository published from a clone is a
**fork**: the list marks it, its details show its source (`u`, **Open source** on the desktop, opens
the source's details) and the source's details list its forks.

**Cloning** (`k` on a repository's details in Explore, **Clone** on the desktop): pick which of your
groups the clone belongs to. It becomes a new project of that group, and you send it to your group
mates yourself. All branches and tags are fetched; issues, pull requests and release notes stay in
the owner's group. The details show who can serve the repository right now (**Access**: the owner
and the mirrors that are online). DeltaX asks the owner first, then the mirrors, online ones first;
a peer that is busy, has an outdated copy or doesn't answer within 45 seconds is skipped for the
next one. Everything that arrives is checked against the owner's signed listing before it is
written (see Security model), so a mirror can serve a repository but can't change it.

A clone remembers its source. Its details in Explore show **On this computer**; `o` (**Open
project**) opens it and `k` (**Update from source**; also `g` in Remote Branches and a button on the
Remote tab) asks for what is new. The source's branches arrive as remote branches named **Source**,
which you merge like a member's (`m`); an update never changes your own branches. Once the owner
hides the repository, its clones can't be updated from the source any more.

**Mirror** (on by default when cloning; `ctrl+r` in Visibility, a button in the Visibility dialog):
a mirror serves its copy to others who clone the repository and publishes a signed mirror listing,
so your Peer ID appears among those serving it. A mirror serves only the owner's signed listing it
holds — never after the owner has hidden the repository, and never a copy older than the one the
requester already knows. Making a clone public lists it as a fork of its source.

The command line searches the same catalog without AND: `deltax katalog [search…] [--yildizli]
[--sirala etkinlik/yildiz/ad]` (see Command line).

### Command line

The same program also works from the command line, like git. AND starts the plugin without
arguments; run with arguments (or outside AND) it becomes a command-line tool. To use it under a short
name, build it as `deltax` into a folder on your `PATH` (or put a copy of `and-plugin-DeltaX` there
named `deltax`):

```bash
go build -o ~/bin/deltax ./Eklentiler/DeltaX        # from AND's root folder
go build -o %USERPROFILE%\bin\deltax.exe ./Eklentiler/DeltaX   # Windows
```

Run the commands in the folder of a project linked to its own folder (or in one of its subfolders);
the project is searched upwards, the way git searches for `.git`. `-C <folder>` runs in another
folder. Every command has a Turkish name and its git counterpart:

| Command | git name | What it does |
|---------|----------|--------------|
| `deltax durum` | `status` | Uncommitted changes (`~` modified, `+` new, `-` deleted) |
| `deltax fark [--hazir] [path…]` | `diff [--staged]` | Diff of the uncommitted (or with `--hazir` the staged) changes, in git's unified format |
| `deltax ekle path…`, `deltax cikar path…` | `add`, `restore --staged` | Stage changes, unstage them (see Committing only some files) |
| `deltax izlemeyi-birak path…` | `untrack` (`rm --cached`) | Remove committed files from the repository with the next commit and leave them in the folder (see Ignoring files) |
| `deltax kaydet -m "message" [-a]` | `commit [-a]` | Commit the changes to the active branch (only the staged ones if anything is staged; `-a` for all) |
| `deltax kaydet --duzelt [-m "message"]` | `commit --amend` | Redo the latest commit with the working folder as it is now and a new message; needs `--force` if the commit was shared with members |
| `deltax etiket [name [commit] [-m message]]`, `deltax etiket -d name` | `tag` | List tags, tag a commit, delete a tag |
| `deltax gunluk [-n N] [--tek-satir] [--grafik [--hepsi]] [commit]` | `log` (`--oneline`, `--graph`, `--all`) | Commit history; branch and tag names next to commits, `--grafik` draws branches and merges |
| `deltax satir-gecmisi path [commit]` | `blame` | The commit, author and date that last changed each line of a file |
| `deltax sakla [-m message]`, `sakla liste`, `sakla geri [n]`, `sakla uygula [n]`, `sakla sil [n]` | `stash`, `stash list/pop/apply/drop` | Stash changes (the folder returns to the latest commit), list, bring back |
| `deltax goster [commit]`, `deltax goster commit:path` | `show`, `show commit:path` | A commit's details and diff; with `commit:path`, a file's contents at that commit (a folder is listed) |
| `deltax ara text [commit] [-b] [-E]` | `grep` | Search the files of a commit (case-insensitive unless `-b`; `-E` regular expression); prints `path:line:text` |
| `deltax agac [commit] [path]` | `ls-tree` | A folder's contents at a commit, with the commit that last changed each entry |
| `deltax dal [name [commit]]`, `deltax dal -d name` | `branch` | List, create, delete branches |
| `deltax gec [-c] branch` | `switch`, `checkout` | Switch branch (`-c`: create a new branch and switch to it) |
| `deltax birlestir source`, `deltax birlestir --iptal` | `merge`, `merge --abort` | Merge a branch, a tip from a member (`member/branch`) or a commit; `--abort` gives up a pending merge |
| `deltax uygula commit` | `cherry-pick` | Apply the change of a single commit from another branch to the active branch as a new commit |
| `deltax tersine-cevir commit` | `revert` | Create a new commit that undoes a commit's change |
| `deltax geri-al [--uzak] path…` | `restore [--theirs]` | Restore files to the latest commit; `--theirs` picks the remote version during a merge |
| `deltax uzaklar` | `remotes` | Tips received from members and how many new commits each has |
| `deltax sikistir`, `deltax dogrula` | `gc`, `fsck` | Compress old (uncompressed) objects; check the repository's integrity (corrupt or missing objects) |
| `deltax sorun [--hepsi] [--etiket l] [--bana]`, `sorun ac title [-m description]`, `sorun etiket no labels`, `sorun ata no members`, `sorun goster no`, `sorun yorum no -m text`, `sorun kapat no [-m text]`, `sorun yeniden-ac no` | `issue` (`list --all`, `new`, `show`, `comment`, `close`, `reopen`) | The project's issues: list the open ones (`--hepsi`: all), open one, show it with its comments, comment, close, reopen; `no` is the number in the list (`#a1b2c3`) or its start |
| `deltax istek [--hepsi]`, `istek ac title [--kaynak branch] [--hedef branch] [-m description]`, `istek goster no`, `istek fark no`, `istek yorum no [--dosya path --satir n] -m text`, `istek onayla no`, `istek kontrol no [--guven]`, `istek birlestir no [--sikistir] [--ileri]`, `istek kapat no`, `istek yeniden-ac no` | `pr` (`list --all`, `new --head --base`, `show`, `diff`, `comment`, `approve`, `check [--trust]`, `merge [--squash] [--ff-only]`, `close`, `reopen`) | Pull requests: list, open (by default the active branch into `ana`), show with commits and changed files, diff, comment, approve, run the checks on the request's tip and attach the signed result (see Checks), merge into the active branch (which must be the target branch; with a merge commit, squashed or fast-forwarded, see Pull requests), close, reopen |
| `deltax kontrol [--guven]` | `check [--trust]` | Run the `.deltax/checks.json` checks in the working folder without publishing anything; exits with a non-zero code when one fails (see Checks) |
| `deltax surum`, `surum yayinla tag [commit] [-t title] [-m notes]`, `surum goster tag`, `surum arsiv tag [-o folder]`, `surum sil tag` | `release` (`list`, `create`, `show`, `download`, `delete`) | Releases: list, publish or edit (notes from the commits since the previous release when empty), show with the commits since the previous release, write the source code as a .zip, delete (the tag stays) |
| `deltax arsiv [commit] [-o folder]` | `archive` | Write a commit's files as a .zip archive |
| `deltax etkinlik` | `activity` | Contributors, commits per week and recent activity |
| `deltax and-ice-aktar git-folder` | `import-and` | Bring an existing Git repository's whole history, branches and tags into this project (see Git bridge) |
| `deltax and-disa-aktar folder [--ciplak]` | `export-and [--bare]` | Write this project's whole history, branches and tags into a new Git repository (see Git bridge) |
| `deltax and-uzak`, `deltax and-uzak kur [folder]` | `and-remote`, `and-remote install` | Print the project's `and://<group>/<project>` address; install the `git-remote-and` bridge so that `git clone and://…` works |
| `deltax projeler` | `projects` | The projects on this computer and their folders |
| `deltax katalog [search…] [--yildizli] [--sirala etkinlik/yildiz/ad]` | `explore [--starred] [--sort activity/stars/name]` | Searches the public repositories in this computer's catalog (`konu:x` or `topic:x` matches topics only); `--yildizli` lists only the ones you starred, and a fork shows its source. The catalog is updated while DeltaX is open in AND |
| `deltax yardim [command]` | `help` | Help |

**Commit references:** `HEAD` (or `@`), a branch name, a tag name, `member/branch` (member name or the start of
the Peer ID), the start of a hash (at least 4 characters); append `~N` (N commits back), `^` (first
parent) or `^2` (second parent) — e.g. `deltax show ana~2`.

- Commits are signed with your AND identity if AND is running with the external connection on in
  Settings; otherwise they are committed unsigned and the command says so (see Signed commits).
- The command line does not connect to AND: local operations work directly on the store in AND's data
  folder (AND's own data folder unless `AND_DATA_DIR` is set). Pushing and pulling need the network,
  so they are done inside AND.
- The author name of commits comes from the identity the plugin saved the last time it ran in AND
  (`kimlik.json`); open DeltaX inside AND once.
- It can be used together with the UI: every changing operation takes the project's lock and reads the
  project data fresh from disk; the UI also refreshes from disk on every operation and when you return
  to the project panel.
- Output is in AND's language (`AND_DIL`, otherwise the language selected in AND). It is colored in a
  terminal; `NO_COLOR` turns color off. Text from group members (messages, authors, file paths and
  contents) is stripped of escape sequences before it reaches the terminal.
- Exit code: `0` success, `1` error (including a merge with conflicts), `2` wrong usage.

### Git bridge (and://)

DeltaX and Git can work on the same history. Three commands connect them:

- **Import:** `deltax and-ice-aktar <git-folder>` (`import-and`) brings an existing Git repository's
  commits, branches and tags into the current project. The repository's active branch becomes the
  project's active branch and the working folder is updated (unless that would overwrite uncommitted
  changes). Running it again later moves the branches forward to Git's new commits.
  A branch that already exists in the project is only moved forward: if the project's branch has commits
  the Git branch doesn't contain, the import stops and **nothing changes** (the error names the branches).
  A tag that already exists in the project is kept.
- **Export:** `deltax and-disa-aktar <folder> [--ciplak]` (`export-and [--bare]`) writes the project's
  whole history, branches and tags into a new Git repository. The folder must be empty or not exist yet;
  `--ciplak` creates a bare repository (for example to host it on a server), otherwise the active branch is
  checked out.
- **Live remote:** `deltax and-uzak` (`and-remote`) prints the project's address, `and://<group>/<project>`.
  `deltax and-uzak kur [folder]` (`and-remote install`) installs `git-remote-and` (a copy of the plugin) into
  the folder, by default the plugin's own folder. Once that folder is on your `PATH`, Git itself works with
  the project:

```bash
deltax and-uzak kur ~/bin            # once
git clone and://<group>/<project>    # the address printed by: deltax and-uzak
git pull                             # brings the project's new commits
git push                             # writes your commits into the DeltaX project
```

How the bridge behaves:

- It works on the DeltaX repository **on this computer** (AND's data folder, or `AND_DATA_DIR`). It doesn't
  touch the network: sharing with the group is still done in DeltaX inside AND.
- `git push` is rejected if it would drop commits from a DeltaX branch: `fetch first` when the project has
  commits you haven't pulled, `non-fast-forward` when your branch is behind. Run `git pull`, then push again.
  `git push --force` overwrites the branch on purpose; it is also the only way to move an existing tag.
- Commits that arrive from Git are signed with your AND identity, the same way as `deltax kaydet` (AND
  running, external connection on in Settings). If the group accepts only signed commits and signing isn't
  possible, the push or import is rejected and no branch changes.
- What doesn't carry over: Git signatures (GPG/SSH) and signed tags' signatures, e-mail addresses (DeltaX
  keeps the author's name; on export the address becomes `<Peer ID>@and.local`), submodules, the executable
  bit and symbolic links (a link becomes a file containing its target). Paths that aren't safe (`..`,
  absolute paths) are skipped.

---

## Technical details

### Version control model

A content-addressed version control model: `Blob` (raw content), `Agac` (tree: path → blob hash map)
and `Commit` (tree + parent(s) + author/message/time). Objects are addressed by
`sha256(type + content)` and stored deduplicated and zlib-compressed under `nesneler/<hash[:2]>/<hash[2:]>` (data
that doesn't compress — zip, png — stays raw; older uncompressed repositories still read fine, and
`deltax sikistir` compresses them too). Packets carry objects in raw form: the wire format did not change
and stays compatible with older members. Finding changes hashes every file; a per-project cache
(`DURUM_ONBELLEK.json`) avoids re-reading files whose size and modification time did not change, so
status and commits stay fast in large folders. Switching
branches writes or deletes only the tracked files that differ between the two commits, and is refused
if it would lose an uncommitted change; merges find the common ancestor and are applied as a
fast-forward or a three-way merge.

Line diffs use Myers's O(ND) algorithm in linear space (git's default is Myers too); the total work is capped, and past the cap the remaining region counts as entirely changed — the diff is still correct, just not necessarily the shortest. As in git, a file with a NUL byte in its first 8000 bytes counts as binary.

### Network protocol

| Channel | Use |
|-------|----------|
| DM (`/and/dm/1.0.0`) | Small control messages — invitation, member/admin list update, push notice, pull request, project announcement and project list request (2.17.0), leaving a group, closing a group. They travel as base64 JSON prefixed with `AND-PROJEAG/1\|` (prefix: `protokol.DeltaXOnEki`); AND doesn't count messages with this prefix as unread, and Özel Chat doesn't show them. Messages that change the group state (invitation and its answer, member list, leaving, closing) go through the outbox; the push notice and the pull request go directly, because the file transfer needs both sides to be online. A message is at most 15 KiB (AND's receiver drops packets over 16 KiB): project announcements are split into as many messages as needed, projects that don't fit in an invitation are announced when the member joins, and a member list that doesn't fit in one message is an error. A member is only told about projects they don't know; a commit that came from the network isn't announced again to online members. Incoming messages are read from AND's DM history (see Persistence). |
| File transfer (`/and/file/2.0.0`) | The actual data — a gzipped tar archive of commit/tree/blob objects, issue, pull request and release events and the commits they point to, named `projeag-<groupID>-<projectID>-<time>.pack`. Before sending, the archive is encrypted with the group secret using AES-256-GCM. A packet that carries only issue events has no push notice; the receiver reports it when it arrives. A packet carries only what the receiver lacks: the files of the commits it already has (the ones the new commits build on) are left out, so a push after a small change carries that change, not the whole snapshot. To a member whose DeltaX said it can read them (the `yetenekler` field of its push notice or pull request, 2.7.0 and later), a changed file over 256 bytes goes as a binary delta against its previous version at the same path — copy ranges from the old version plus the new bytes — when that is less than half the file; files over 64 MiB always go whole. Older versions don't send the field and keep getting whole files. |
| Encrypted mirror (2.13.0) | Control messages go directly (never broadcast) on the plugin P2P channel `katalog`, as types `sa_iste` (an admin asks a node to host the group: group ID and name, founder, admins, the members' Peer IDs and names), `sa_yanit` (accepted or declined, with the mirror's generation and quota), `sa_uyeler` (the current member list), `sa_birak` (stop hosting, or stopped hosting), `sa_sifirla` (delete what is stored and start a new generation), `sa_cek` (a member asks for the packets after its cursor) and `sa_durum` (nothing new, full, busy or not hosting); none of them carries the group key. Data goes over the file transfer: a member uploads `aynaya-<groupID>-<random>.pack`, the group-key AES-256-GCM encryption of a header (project ID and name, uploader, time) followed by the same gzipped tar as a group packet, without deltas. The mirror stores it as received and numbers it; to a member's `sa_cek` it sends `aynadan-<groupID>-<random>.pack`, a plain header listing the packets (sequence, size, uploader, time) followed by the encrypted packets, at most 500 packets or 64 MiB per bundle. A mirror serves at most 2 members at a time and each member once every 10 seconds. |
| Plugin P2P channel (`katalog`) | The public catalog (2.8.0 and later). Every message is a gzipped JSON of signed listings, at most 46 KiB, signed by the sending AND identity; AND limits a plugin to 30 messages a minute and DeltaX sends one every 3 seconds at most. A listing is broadcast to everyone who is on the channel; a DeltaX that has just opened asks two peers directly (`iste`) for the listings they received after a point in time, page by page (200 listings a page, 25 pages a peer). A peer answers a request only when it comes directly from the requester, and at most once every 20 seconds per peer. Older DeltaX versions don't join the channel. Cloning (2.9.0 and later): a `klon` request goes directly to one peer (the owner or a mirror) with the repository, the sequence number of the listing the requester knows and the tips it already has (at most 64); the peer either answers with a `klon_yanit` (busy, doesn't serve it, outdated copy) or sends the repository over the file transfer as `projeacik-<repository>-<request ID>.pack`: the same gzipped tar of objects as a group packet, carrying only what the requester lacks, not encrypted (the repository is public), whose first entry is the owner's signed listing and the request ID. A peer serves at most 2 clones at a time, queues up to 8 and accepts one request per peer every 30 seconds. |
| Own devices (2.16.0) | AND's own-devices channel (`and-cihaz-v1`, plugin API 6): only between devices that proved they hold the same identity, end-to-end encrypted. On the channel `deltax-cihaz` a device sends a summary (`ozet`: its groups with a content hash, change and join times, the groups it left, every project's branch tips, members' tips and the hashes of its event and tag sets, at most 40 KiB a message); the other side asks (`iste`) for what it lacks. A group goes as its whole record (`grup`, with the group key; as a file `dxg-<groupID>.json` when it doesn't fit a message), a project as a file `dxc-<groupID>-<projectID>-<time>.pack`: the same gzipped tar as a group packet (with deltas), encrypted with the group key, carrying all branches, members' tips, tags and, when they differ, all events — without the history the asker already has — and the project's record (branches, active branch, members' tips, tips sent to members). A device sends its summary when it has changed, when another device appears, when the other side doesn't know its latest summary and every 5 minutes; summaries and packets leave in order, so an older state never arrives after a newer one. |

### Security model

- **Group secret:** every group has a random 32-byte AES key that is sent by DM only to invited members. Packets are encrypted with this key — nobody outside the group (even if connected to the same AND network) can decrypt the content.
- **Integrity:** the name of every object in a packet is its own sha256 hash; when unpacking, the hash is recomputed and checked, and entries that don't match are silently skipped. A delta entry is first rebuilt from its base (a broken delta is skipped the same way) and the result is checked against its name; if the base is missing on the receiving side, applying the packet stops with an error instead of leaving the commit incomplete.
- **Signed commits:** every commit is signed with its author's AND identity (see Signed commits); you can see that a commit really came from that peer and was not changed afterwards, without trusting the "Author" name in it.
- **Signed issues and pull requests:** their events are signed the same way; closing and reopening is applied only when validly signed by the author, the founder or an admin, approving and merging only when signed by a group member, updating a pull request only when signed by its author (see Issues, Pull requests).
- **Checks run only with consent.** A pull request's checks never start by themselves: a checks.json runs on a computer only after its commands were shown there and approved, and the approval is bound to the file's SHA-256, so a changed file asks again. Checks run in a temporary copy of the request's tip without AND's plugin key, are stopped together with all their child processes on timeout or cancel, and only each check's name, result and duration are published — never its output. A result counts only when validly signed by a group member, on a pull request that isn't merged (see Checks).
- **Encrypted mirrors see no content.** Packets are encrypted with the group key on the member's computer; the mirror gets neither the key nor anything derived from it. It hosts a group only after its owner accepts, accepts uploads only from the group's current members (by the Peer ID verified by AND's file transfer, within the group's quota) and serves only them. Its control messages count only when sent directly, and member lists, resets and stop requests only from the group's founder or admins. A member accepts a bundle without asking, but only from a mirror of its group, only while it is waiting for one (up to 10 minutes) and only up to 4 GiB. Every packet in it is checked with the group key: the uploader written inside the encrypted packet must match the uploader the mirror recorded and be a member of the group, and a packet can't write to another group's project. A mirror can't change packets; it could only withhold them or serve an old one again, and a tip of a member's branch older than the one you already have from the mirror is ignored.
- **Automatic file consent only from group members:** AND's file-transfer consent flow is preserved. A file with the `projeag-` prefix is accepted automatically only if the sender's Peer ID as verified by libp2p (`FileConsentReq.SenderID` — it can't be spoofed) belongs to a member of a group known locally; otherwise manual consent is requested as usual.
- **Target check on pull requests:** when a member's pull request is answered automatically, the Peer ID given in the request is compared with the group member list known locally at that moment — so nobody can redirect data outside the group by giving a fake target Peer ID. The requested project must also belong to the group the request is made for: another group's project can't be taken even if its ID is known.
- **Incoming IDs and counts are limited.** Group and project IDs in messages are checked before they become part of a file path; an invitation can't write outside the groups folder. At most 50 unanswered invitations are kept (10 per person), and announcements and packets can open at most 500 projects in a group.
- **Founder and admin verification.** Invitation/roster/close messages are accepted only if the sender's peer ID matches the already known `KurucuPeer` (founder) or `Yoneticiler` (admins) list — someone who has never been a member of the group can't take over the roster with a fake message.
- **Only invited people can join.** An "accept" answer is applied only if an invitation for that group was really sent to that peer and the answer arrived within 30 days. Sent invitations are kept on disk; an invitation counts as used once it has been answered (accepted or rejected).
- **Old requests are not answered.** No packet is sent for a pull request older than one hour that arrived while DeltaX was closed; an invitation older than 30 days is not listed.
- **Signed catalog listings.** A listing (public repository, star, mirror) is signed over its exact bytes by its author's AND identity; the signature is checked against the public key in the author's Peer ID, so a relay can neither forge nor alter one. A repository listing's owner is its signer. A listing replaces an older one only with a higher sequence number, removals are signed the same way and kept for a year so an old copy can't bring a repository back, and listings dated more than 10 minutes into the future are rejected.
- **Catalog limits.** A listing is at most 8 KiB; names, descriptions and topics are checked for length and may not contain control characters, line separators or invisible formatting characters (bidirectional overrides, zero-width spaces, BOM), so a name can't imitate another or be shown reversed. The catalog keeps at most 20,000 listings and at most 100 repositories, 2,000 stars and 200 mirrors per author; your own listings are never evicted. Hidden authors' listings are neither stored nor relayed.
- **Making a project public is restricted.** Only the group's founder or an admin can publish or hide a project, and only the identity that published it can update or hide its listing; this is checked where the listing is signed, not only in the interface.
- **Verified clones.** A clone packet is accepted only from the peer it was requested from, only while that request is pending and only up to 4 GiB; any other `projeacik-` file is rejected without asking. Its first entry must be the owner's signed listing of the requested repository together with the request ID, and the listing's signature, owner and sequence number (never older than the one already known) are checked before any object is written. Every object is checked against its hash, only commits, trees and files are accepted, the unpacked size is capped, and the listing's branch and tag tips must arrive complete with their whole history. Paths in the trees may not contain `..`, `.git`, `:`, backslashes, empty parts or control characters, so a repository can't write outside its folder. If any check fails, a new clone is removed entirely and an update changes no branch.
- **Own devices only.** Device sync runs only on AND's own-devices channel, which connects only devices that proved they hold the same identity's private key and encrypts end to end; a group's key leaves the device only there. What arrives is still checked: IDs, branch names and hashes are validated, objects are checked against their names, a branch is only fast-forwarded (never rewritten) and only if the group's signing rule and branch protection allow it, and a working folder with uncommitted changes in the affected files is never overwritten.
- **Mirrors can't change a repository.** A mirror only passes on the owner's signed listing and the objects it names; its own mirror listing is signed by the mirror and only says that it serves the repository.

### Persistence

All data is stored locally under `AND_DATA_DIR/DeltaX/` — nothing is sent to a central server:

```
DeltaX/
  gruplar/<groupID>.json
  projeler/<projectID>/meta.json       (branches, active branch, remote branches, tags, tips, pull request tips and issue events pushed to members, path of the linked working folder; for a clone, its source and mirror state; each of your other devices' branch tips at the last sync)
  projeler/<projectID>/GORULEN.json    (when you last saw each issue, pull request and release; for the "new" marks)
  projeler/<projectID>/OLAYLAR.json    (hashes of the issue, pull request and release events, in the order they arrived; the events themselves are in the object store)
  projeler/<projectID>/kontrol_guveni.json (SHA-256 of the checks.json contents you approved to run on this computer)
  projeler/<projectID>/nesneler/…      (content-addressed commit/tree/blob store, zlib-compressed)
  projeler/<projectID>/DURUM_ONBELLEK.json (file size/time → hash cache; rebuilt if deleted)
  projeler/<projectID>/calisma/…       (default working folder — when the project isn't linked to a folder of your own)
  projeler/<projectID>/SAKLANANLAR.json (stashed changes; each one is a commit object)
  projeler/<projectID>/HAZIRLIK.json   (staged files, only while something is staged)
  projeler/<projectID>/ISLEM.json      (while a conflicting merge, cherry-pick or revert is pending: its type, the other side, the conflicting files, the suggested message; MERGE_HEAD next to it for a merge)
  bekleyen_davetler.json               (invitations you received and haven't answered yet)
  gonderilen_davetler.json             (invitations you sent that are waiting for an answer)
  es_yetenekleri.json                  (what each member's DeltaX said it can read in packets, e.g. deltas)
  dm_imleci.json                       (how far AND's DM history has been processed)
  kimlik.json                          (your name and Peer ID — the command line uses them as commit author)
  katalog.json                         (the public catalog: signed listings as received, when each arrived, hidden authors)
  sifreli_ayna/baglantilar.json        (your state with each group's encrypted mirrors: cursor, generation, last sync, pushes waiting for them)
  sifreli_ayna/gelen_istekler.json     (requests to host a group that wait for your answer; dropped after 7 days)
  sifreli_ayna/barindirilan/<groupID>/ (as a mirror: durum.json with the group's members, admins, generation and packet index, and the encrypted packets <n>.pack)
  cihazlar.json                        (your other devices with the same account: name, platform, last sync)
  silinen_gruplar.json                 (groups you left or closed and when, for 180 days, so another device doesn't bring them back)
```

DeltaX reads group messages from AND's DM history and writes how far it has processed them to
`dm_imleci.json`: messages that arrived while it was closed are processed in order on the next
start, and the same message is never processed twice. On the very first start earlier messages are
not processed. With an older AND that has no history, only messages that arrive while DeltaX is open
are received.

---

## Limitations

- **Large groups.** The member list travels in a single direct message: beyond roughly 100 members (depending on the length of names, branch rules and mirrors) invitations and member updates can't be sent, and DeltaX says so.
- **File transfer needs both sides to be online.** Group messages (invitation, member list, leaving, closing) are delivered to an offline recipient when they connect, and those that arrive while DeltaX is closed aren't lost; but a push packet and a pull request only work while the other side is connected at that moment, unless the group has an encrypted mirror (see Encrypted mirror).
- **An encrypted mirror stores whole packets.** Packets left on a mirror carry whole files (no deltas), and a mirror keeps at most 2 GB per group; when it is full, a reset makes the members upload what they have again. AND's background scheduler only runs in the desktop AND: a mirror or member running in a terminal or on the phone syncs while DeltaX is open.
- **AND's DM history is limited.** The history keeps at most 300 machine messages (separately from people's messages); if DeltaX stays closed for a very long time, the oldest group messages may drop out. The member list converges again with the next update.
- **The founder can't be changed or handed over.** Only an "admin" (backup founder) can be appointed — see Usage/"Appoint an admin". The founder can't "leave" a group — they can only close the group entirely.
- **Renames are not detected.** A moved or renamed file counts as a delete plus an add in a merge; if one side moved a file and the other changed it, the change stays at the old path. In binary files a conflict covers the whole file.
- **Large files.** There are limits of 200 MB for single files included in a snapshot, 16 MB or 1 million lines for line diffs and 2 MB for files that can be opened in the built-in editor; anything larger is skipped/reported. Binary files get no line diff (an external editor/file manager can be used). The built-in editor keeps a file's line endings and tabs exactly; it doesn't open files it couldn't save back unchanged (binary or non-UTF-8 files, files with mixed line endings or control characters and, in the terminal, files over 10,000 lines).
- **Symbolic links and file permissions are not stored.** Symbolic links are not tracked; the executable bit (`chmod +x`) is not recorded.
- **No folders or checks on the phone.** See On the phone.
- **Cloning needs a peer that is online.** A public repository can be cloned or updated only while its owner or one of its mirrors is online on AND's network. The catalog only reaches DeltaX instances that are online; listings published while you were away arrive when your DeltaX asks its peers. A clone takes the repository's commits, branches and tags; its issues, pull requests and releases stay in the owner's group.
- **Own devices sync on the same network.** AND finds your other devices on the local network; devices on different networks don't sync with each other (each still gets members' pushes). DeltaX has to be running on both (AND's background scheduler keeps it running on the desktop). Commits are synced, uncommitted work in a working folder isn't. If a group is changed on two devices at the same time, the later change wins.

---

## Manifest

```json
{
  "name":        "DeltaX",
  "label":       "DeltaX",
  "version":     "2.20.0",
  "description": "Özel gruplar kurup kendi sürüm kontrol sistemiyle birlikte proje geliştirme — merkezi ağ dışında, yalnızca grup üyeleri arasında uçtan uca şifreli senkronizasyon",
  "author":      "AND",
  "permissions": ["dm", "file", "sign", "p2p", "background"],
  "schedule_seconds": 300,
  "category":    "development",
  "ui":          1,
  "web_ui":      "index.html",
  "requires":    []
}
```

It asks for the `dm` (group messages), `file` (project packets), `sign` (signing commits with your identity), `p2p` (the public catalog and encrypted mirrors) and `background` (2.13.0: the desktop AND keeps DeltaX running and wakes it every `schedule_seconds` for the encrypted mirror) permissions the first time it is
opened; AND asks again for a new permission when an older DeltaX is updated. Without `p2p`, only Explore and public repositories are off, and Explore says why. (The description in the manifest is in Turkish; AND shows it translated in the other
interface languages.) `ui` lets AND's desktop open DeltaX with its components; `web_ui` is the rich
project page (see Rich project page).

---

## Source

Source code: [this repository](.). The plugin is the `eklenti` package: the paths below are inside
`eklenti/`, except those starting with `/`, which are at the repository root. The root `main.go` only
calls `eklenti.Main()`, so AND's mobile app can build the same package into its own process
(`eklenti.New`).

| File | Contents |
|-------|--------|
| `/main.go` | The program: `and-plugin-DeltaX`, the `deltax` command line and `git-remote-and` (calls `eklenti.Main`) |
| `main.go` | Manifest (`Manifest`), entry point (`Main`), styles |
| `gomulu.go` | Running inside AND's own process on the phone (`New`): the identity wait screen, the folder and checks limits, where the rich page is written |
| `model.go` | Bubble Tea model, async commands, DM envelope handling (`zarfIsle`) |
| `isleyiciler.go` | `Update`: one handler per message type; refreshes a screen's summary when you enter it |
| `gecmis.go` | Reading from the DM history, the cursor, the ledger of sent invitations |
| `istemci.go` | The AND API used by DeltaX (tests use a fake) |
| `keys.go` | Keyboard event handlers per screen |
| `view.go` | Screen rendering (AND design system: breadcrumb, lists, two-column panels, dialogs) |
| `inceleme.go` | Files changed by a commit and their diffs, reverting a change, the number of new commits on remote tips, diff folding, relative time |
| `store.go` | Group/project persistence |
| `vcs.go` | Content-addressed object store, branch/commit/diff/merge, log search |
| `fark.go` | Line diff (Myers, linear space), binary file detection |
| `birlestir.go` | Three-way merge (file and line level, diff3), pending merge, abort, taking the remote version |
| `cakisma.go` | Reading a file's conflict markers into regions and writing the chosen sides back |
| `cakisma_ekran.go` | The conflict resolver: the terminal screen, the desktop view and the rich page's data |
| `delta.go` | Binary delta: encoding an object as copy/insert commands against a base, and rebuilding it with bounds checks |
| `paket_delta.go` | Incremental packets: leaving out what the receiver's known commits already hold, delta entries, the members' advertised capabilities |
| `etiket.go` | Tags, sending and receiving them, amending the latest commit, log decorations |
| `hazirlik.go` | Staging: stage, unstage, build the tree from staged files |
| `sakla.go` | Stashing, line history (blame), log graph |
| `imza.go` | Signing commits with the AND identity and verifying them (public key from the Peer ID) |
| `dal_koruma.go` | Branch protection rules: storing and spreading them with the member list, checking commits, merges and incoming tips against them, merging trees without touching the working folder |
| `dal_koruma_ekran.go` | The branch protection screen in the terminal and its dialog on the desktop |
| `istek_yontem.go` | Pull request merge methods: merge commit, squash (and recognizing a squash commit later), fast-forward |
| `istek_yontem_ekran.go` | Choosing the merge method: the terminal screen and the desktop dialog |
| `kontrol.go` | DeltaX Checks: reading `.deltax/checks.json`, approval per content, running the checks in a temporary copy of a commit with timeouts, the signed result event and the badge |
| `kontrol_surec_unix.go`, `kontrol_surec_windows.go`, `kontrol_surec_diger.go` | Starting a check through the system shell and stopping it with all its child processes (a process group on Unix, `taskkill /T` on Windows) |
| `sifreli_ayna.go` | Encrypted mirror: control messages, the encrypted packet and bundle formats, the mirror's storage and quota, incoming requests, preparing an upload and applying a bundle with all its checks |
| `sifreli_ayna_ag.go` | Encrypted mirror in the model: handling control messages, uploads and pulls, serving members, file consent, the periodic sync and the background scheduler |
| `cihaz_esitle.go` | Own-device sync: the summary, request and group messages, packets with the project's record, applying a record (fast-forward, divergence as a remote tip, new and deleted branches), group change and join times, left groups, the device registry |
| `cihaz_ag.go` | Own-device sync in the model: the device list and summary tick, polling, the reply rule, reflecting changes on screen, the My devices card and the terminal line |
| `sifreli_ayna_ekran.go` | Encrypted mirror screens: the group's mirrors and adding one, hosting on the main menu, the desktop sections and dialog |
| `kontrol_ekran.go` | Checks in the interface: `c` and the confirmation in the terminal, the card, button and dialog on the desktop, publishing the result |
| `cli_kontrol.go` | `deltax kontrol` and `deltax istek kontrol` |
| `bakim.go` | Object compression (gc), repository verification (fsck), status cache |
| `depo.go` | Operations that change a project (commit, branch, merge): project lock, fresh reads from disk |
| `cli.go` | Command line (`deltax status`, `commit`, `log` …), commit references, unified diff format |
| `katalog.go` | The public catalog: signed listings (repository, star, mirror), validation, limits, the local store, search and counts |
| `katalog_ag.go` | The catalog on AND's plugin P2P channel: message codec, broadcasting, asking peers for missing listings, the send queue |
| `acik_depo.go` | Making a project public: building and signing its listing, permission checks, hiding, re-signing when the branches change |
| `kesfet_ekran.go` | Explore and Visibility: terminal screens, the desktop page and dialog, confirmations |
| `acik_klon.go` | Cloning a public repository: the request and answer on the catalog channel, preparing and serving the packet (owner and mirrors), checking and applying a received packet, updating from the source, mirror listings |
| `yildiz.go` | Stars and forks: the signed star listing, starring from Explore, the starred filter, a repository's forks and going to a fork's source |
| `klon_ekran.go` | Cloning in the interface: the terminal screen and the desktop dialog, the clone rows and buttons in Explore, updating from the source, the mirror switch in Visibility |
| `katalog_cli.go` | `deltax katalog` |
| `crypto.go` | AES-256-GCM encryption with the group secret |
| `sync.go` | DM control protocol, packet creation/application, push/pull/invite/admin |
| `ignore.go` | Ignore rules (`.gitignore` syntax) and scanning the working folder |
| `klasor.go` | Linking the project to a folder the user picks, and folder checks |
| `editor.go` | Built-in file listing/reading/writing/deleting |
| `export.go` | Exporting a project as a `.zip` |
| `and_kopru.go` | Git bridge: importing a Git repository, exporting to Git, the `and://` address and the `git-remote-and` remote helper (clone, fetch, pull, push) |
| `ceviri.go` | Embeds the translations of the plugin's texts (`ceviri.json`); the interface opens in AND's language |
| `/internal/dil/` | DeltaX's own dictionary: the same `dil.T`/`dil.F`/`dil.N` calls as AND's, with DeltaX's translations kept out of AND's shared catalog |
| `webui.go` | The rich project page: embedding and writing out `assets/ui`, when the page is shown, the classic/rich view switch, messages with the page |
| `webui_veri.go` | The page's read-only requests: folder listing, file, branch graph, commit, diff, activity |
| `webui_konu.go` | The page's Changes, Issues, Pull requests and Releases tabs: lists, details, a pull request's diff with line comments, and running the page's actions through the classic handlers |
| `webui_metin.go` | The page's texts in AND's language (with plural forms) |
| `assets/ui/` | The page itself: `index.html`, `app.js` (tabs), `vurgu.js` (syntax highlighting), `md.js` (Markdown), `app.css` |
| `onizleme_test.go` | Preview server for the page (build tag `onizleme`): a sample project in the browser, wired to the real model — `DELTAX_ONIZLEME=127.0.0.1:8765 go test -tags onizleme -run TestOnizleme ./Eklentiler/DeltaX/eklenti` |

---

## Version history

| Version | Change |
|-------|------------|
| 2.20.0 | Automatic sync made robust. Security: a member can't request another group's project; a malformed group ID in an invitation can't write a file outside the groups folder; pending invitations and projects opened from the network are limited. When several members announce the same commit, its content is downloaded from only one of them, and from the next if no answer comes; at most four projects are pulled at a time. In groups with many projects, invitations and announcements no longer get lost to AND's message limit; a member who reconnects isn't sent the same list again; commits made by merging or from the command line are announced too. An open file question doesn't hold up members' packets and closes after 30 seconds. Background sends don't mark the user's operation as finished; a packet whose notice didn't arrive counts as sent; projects whose name starts with "proje-" aren't renamed; temporary packets of interrupted sends are deleted |
| 2.19.0 | New commits are announced to online members and pulled automatically; the branch is fast-forwarded if it is behind and the working folder is clean. The rich page shows arrivals live |
| 2.18.0 | Group messages are processed as soon as they arrive (DM wake-up); packets are prepared faster; no stale push notice for a commit that was already received |
| 2.17.1 | Packets to send are prepared in the user cache, outside AND's data folder (AND doesn't send files from its data folder) |
| 2.17.0 | Automatic sync: online members announce the group's projects to each other and missing projects are pulled; a **Sync** button in the group view. An invitation carries the list of the group's projects |
| 2.16.0 | Your own devices: devices with the same account on the same network keep groups, projects, branches, tags, issues, pull requests and releases in step by themselves (AND's own-devices channel, plugin API 6); diverged branches appear in Remote Branches as the device's tip. A My devices card with Sync now on the home screen, a Devices line and **e** in the terminal. A group remembers when it last changed and when you joined it; a left group is remembered for 180 days |
| 2.15.0 | The rich page on the phone: compact header, always-unified diffs, wrapped code lines, finger-sized buttons and rows, the selected tab always in view, 16 px text fields (no iOS zoom). Fixed a doubled ✓ in a commit's signature line. A preview server for the page (`onizleme_test.go`) |
| 2.14.0 | On the phone: AND's Android and iOS apps run DeltaX in their own process (the code moved to the `eklenti` package; `eklenti.New`). There, projects live in DeltaX's own folder, folder actions, exporting and checks are off, and the rich page is written to AND's data folder. DeltaX's translations no longer go into AND's shared catalog (own dictionary, `internal/dil`) |
| 2.13.0 | Encrypted mirror: an always-on DeltaX keeps a group's packets encrypted with the group key, without ever getting the key, and hands them to members who come online later. The founder or an admin adds one by Peer ID (`a` › `n` in the group panel), its owner accepts on Main menu › **Encrypted mirror**; pushing to everyone also leaves the change there, and members sync with it every 5 minutes, when AND's background scheduler wakes DeltaX (new `background` permission) or with `e` |
| 2.12.0 | Required checks: a protected branch can require passing checks (`c` in the branch protection screen, **Checks must pass before merging** in the desktop dialog); such a request is merged only when the badge on its latest commit says passed. The pull request lists show ✓/✗, and a request that changes `.deltax/checks.json` warns its reviewers |
| 2.11.0 | DeltaX Checks: a project lists its tests and linters in `.deltax/checks.json`; `c` on a pull request (**Run checks** on the desktop, `deltax istek kontrol`) runs them on your computer in a temporary copy of the request's tip and attaches a signed ✓/✗ result, shown as a badge on the request and in the rich page's list. A checks.json runs only after you approve its commands (again when they change), the output stays on your computer, and `deltax kontrol` runs the checks in the working folder for scripts and git hooks |
| 2.10.0 | Stars and forks: `y` in Explore (**Star** on the desktop) stars a repository with a listing signed by your AND identity, or removes the star; `f` (the **Starred** filter, `deltax katalog --yildizli`) shows only the repositories you starred. Forks are marked in the list, a fork's details lead to its source (`u`, **Open source**) and a repository's details list its forks |
| 2.9.0 | Cloning public repositories: `k` in Explore (**Clone** on the desktop) fetches a repository with all its branches and tags from its owner or a mirror into a new project of one of your groups; everything is checked against the owner's signed listing before it is written, and a packet nobody asked for is rejected. A clone remembers its source (shown in the project header and in Visibility) and gets what is new with **Update from source** (`k` in Explore, `g` in Remote Branches) as remote branches named Source. Cloners can be mirrors (on by default) and serve the repository while its owner is away; a published clone is listed as a fork |
| 2.8.0 | Public repositories and Explore: the group's founder or an admin publishes a project to a catalog that every DeltaX shares over AND's plugin P2P channel (`y` in the project panel, Visibility on the desktop). The listing is signed by its owner, carries the branch and tag tips, updates itself when they change and can be hidden again; Explore (main menu, a card on the desktop home screen, `deltax katalog`) searches it by name, description, language and topic, sorts by activity, stars or name, and can hide an author. Needs AND's new `p2p` permission |
| 2.7.0 | Smaller packets for large repositories: a push or pull carries only what the receiver lacks — before, every packet after the first also carried every unchanged file of the snapshot — and a changed file goes as a binary delta against the version the receiver has, to members whose DeltaX says it can read deltas (older versions keep getting whole files) |
| 2.6.0 | Pull request merge methods, like GitHub's merge button: create a merge commit (the default), squash and merge (one commit whose message carries the request's commits' messages; recognized as merged on every member, accepted on protected branches when its contents are exactly the merge) or fast-forward; `b` opens the choice in the terminal, a dialog on the desktop, a select next to Merge on the rich page, `deltax istek birlestir --sikistir/--ileri` on the command line. A visual conflict resolver: during a merge, cherry-pick or revert each conflict region of a file is resolved by taking the local side, the remote side or both (`z` in Changes, **Resolve** on the desktop and the rich page); unpicked regions keep their markers |
| 2.5.0 | Branch protection: the group's founder or an admin protects a branch (`p` in Branches, a button and a dialog on the desktop, Settings in the rich page); a protected branch can't be deleted or have its history rewritten, and can require pull requests, a number of approvals (0–10) and commits signed by group members. The rules travel with the member list and every member enforces them when committing, merging, pulling and receiving a Git push; pull requests show the approvals still needed |
| 2.4.0 | The rich project page gets its own Changes (stage, revert, commit, stash), Issues and Pull requests (timeline, comments, labels and assignees, line comments on the diff, approve and merge) and Releases tabs instead of the classic view; the page opens a new project on Code and remembers its tab when switching back from the classic view. Fixes: save buttons of forms say "Save changes" instead of the commit's "Save"; the open/closed state of issues is translated; a pull request merged by fast-forward showed no commits and "changes no files" — merging a request now always creates a merge commit, a merged request's base is found even when the merge was noticed after a later commit, and a fast-forward merge is remembered on the computer that did it |
| 2.3.0 | Rich project page on the desktop, laid out like a code-hosting site: Code (syntax highlighting, README), History (branch graph, side-by-side diff), Activity (yearly heatmap) and Settings (`and://` address, cloning with git); a switch back to the classic view. The project summary is refreshed after a commit, branch switch or pull on the desktop |
| 2.2.0 | A commit message that says "fixes #no" closes the issue; notifications and "new" counters for new issues, pull requests and releases; code search (`deltax ara`, `/` in the code browser, the search box on the desktop); line comments on pull requests; labels and assignees with filters; branch log, graph, cherry-pick and blame on the desktop; a per-group rule that rejects unsigned commits and events. Markdown on the desktop (README, issue and pull request texts, comments, release notes). `.gitignore` files in subfolders are read, and a committed file stays tracked even if it matches an ignore rule (`deltax izlemeyi-birak` stops tracking it). Fixes: the built-in editors no longer change files (the terminal editor turned tabs into spaces, doubled CRLF line breaks, cut files over 10,000 lines and couldn't add lines to files over 99 lines; the desktop editor saved CRLF files as LF and could corrupt binary files); an unsigned pull request can't be approved (its author could approve it); signatures are verified without libp2p (the plugin is about 6.5 MB smaller) |
| 2.1.0 | Like GitHub: issues (open, comment, close, reopen; `deltax sorun`) and pull requests (commits, changed files and diff against the target branch, approve, merge, automatic update and "merged" state; `deltax istek`), a code browser (any branch, tag or commit, last commit per entry, README; `deltax agac`, `deltax goster commit:path`), releases (tag + notes generated from the commits since the previous release, source code .zip; `deltax surum`, `deltax arsiv`) and an activity page (contributors, weekly commits, recent activity; `deltax etkinlik`) on the desktop, in the terminal and on the command line; signed events that travel in the encrypted packets together with the requests' commits and go at once to online members |
| 2.0.0 | Like git: a project works in your own folder (`.gitignore` is read, switching branches leaves untracked files alone); the `deltax` command line (status, diff, commit, log, branch, switch, merge, tag, stash, blame, cherry-pick, revert, gc, fsck); line-level three-way merge (diff3), abort and take-remote; Myers diff (2000-line limit gone, binary detection); staging, tags, amend, log graph; commits are signed with the author's AND identity (`sign` permission, AND API 3); objects are compressed, status doesn't re-read unchanged files |
| 1.8.0 | UI mode: on AND's desktop DeltaX opens with AND's components |
| 1.7.1 | State files and the working folder are written atomically: a crash or power cut while saving can't corrupt group, project and object files |
| 1.7.0 | Interface in AND's language (6 languages) |
| 1.6.0 | New look: AND design system (breadcrumb, active branch, lists with a selection bar and windowing, summary and latest commits on the main menu, projects and members side by side in the group panel, status card and shortcut actions in the project panel). Commit details and per-commit file diffs, creating a branch from a commit, reverting a change, deleting a branch, the number of unmerged commits on remote tips, requesting a pull from everyone online, suggestions of connected AND nodes when inviting, folded diffs. Fixed a fake blank line in the diff of a new or deleted file |
| 1.5.0 | Group messages are never missed: incoming ones are read from AND's DM history (those that arrived while it was closed are processed at startup), those that change the group state go through the outbox; sent invitations are kept on disk (30 days), and rejections are reported; old pull requests are not answered; when inviting, the Peer ID format, inviting yourself and inviting an existing member are checked; machine messages don't show up in Özel Chat or in AND's unread count |
| 1.3.0 | The plugin was renamed from **ANDSnap** to **DeltaX** (including the directory, the manifest and the data folder `AND_DATA_DIR/DeltaX/`) |
| 1.2.0 | The plugin was renamed from **proje_ag** to **ANDSnap** (including the directory, the manifest and the data folder `AND_DATA_DIR/ANDSnap/`) |
| 1.1.0 | `.projeagignore`, appointing an admin (backup founder), built-in file editor, search in the log, exporting a project as a `.zip`, applying the AND theme automatically, quitting the main menu with `esc` |
| 1.0.0 | First version — groups, its own version control system, end-to-end encrypted P2P push/pull/merge |
