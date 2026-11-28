# blf top

Sources: the gx map `blf:top` and its closed tickets 01 to 14. Where two tickets disagree, the later
one wins. Choices made while writing this spec are listed under "Self-decided design questions".
Terms in this spec come from `GLOSSARY.md`: grouped view, tree view, app row, system row, quit, force
quit, impact and owner.

## Problem Statement

I open a tool such as top, htop, btm or btop to answer one question: what is eating my CPU and
memory? These tools show too much at once and are hard to read. They list single processes, so ten
`claude` sessions of 300 to 650 MB each never show their total of about 4 GB. Stopping the culprit
also means working out which process to signal.

## Solution

`blf top` is a full-screen, interactive TUI for macOS.

- Two bars at the top show the CPU and memory use of the whole Mac.
- The grouped view lists one row per app or program, with its total memory and CPU, biggest impact
  first. A row opens to show its processes.
- The tree view shows which process started which, with totals on parents.
- I can quit or force quit my own apps and processes, always after a confirm box.
- The screen holds still while I move, and the tool costs little while it runs.

## User Stories

Starting and the header

1. As a Mac user, I want to run `blf top` and get a full-screen view, so that I see at once what uses my Mac.
2. As a Mac user, I want memory numbers on the first screen and CPU numbers about half a second later, so that I do not wait for an empty screen.
3. As a Mac user, I want an ellipsis where a CPU number is not known yet, so that I do not read it as zero.
4. As a Mac user, I want a CPU bar with a percent of the whole Mac and the number of busy cores, so that I know how loaded the Mac is.
5. As a Mac user, I want a memory bar with used and total memory, so that I know how full memory is.
6. As a Mac user, I want to see swap used and memory pressure, so that I know whether memory is really a problem.
7. As a Mac user, I want warning colors on the bars and on pressure, so that trouble stands out.
8. As a Linux user, I want `blf top` to say it works on macOS only and exit with code 1, so that I am not shown a broken screen.
9. As a Mac user, I want `blf top` run as root to tell me to run it without sudo and exit with code 1, so that I never signal other users' processes by mistake.
10. As a Mac user, I want to exit with `q` or `ctrl+c`, so that leaving is easy.

Grouped view

11. As a Mac user, I want the grouped view at start, so that the biggest users are visible without any key.
12. As a Mac user, I want one row per app bundle that includes its helpers, so that an app's real total is one number.
13. As a Safari user, I want Safari's web page, network and GPU processes counted under Safari, so that Safari's total is honest.
14. As a Safari user, I want each web app from the Dock as its own row under its own name, so that I can tell them apart from Safari.
15. As a Mac user with two copies of an app, I want same-named rows to show their app folder, so that I quit the right copy.
16. As a developer, I want all copies of one program in one row, so that ten `claude` sessions show one total.
17. As a developer, I want a program started in a terminal to have its own row, so that the terminal's row shows only the terminal.
18. As a developer, I want rows named after the command I ran, so that I see `claude` and not a version number.
19. As a developer, I want `node`, `python`, `ruby`, `bun` and `deno` rows named after the script or module, so that I can tell my tools apart.
20. As a Mac user, I want each row to show a process count when it has more than one, so that I know there is something to open.
21. As a Mac user, I want each row to show memory, a memory bar and CPU in cores, so that I can compare rows at a glance.
22. As a Mac user, I want an idle CPU number shown as a dim dot and busy numbers colored, so that busy rows stand out.
23. As a developer, I want an "under kitty" note on rows and process lines, so that I know where a program was started.
24. As a Mac user, I want to open a row and see its 5 biggest processes, so that I find the heavy one.
25. As a Mac user, I want an "N more" line with the memory of the hidden processes, which I can open, so that I can reach all of them.
26. As a developer, I want each process line to show its working folder and arguments, so that I know which session it is.
27. As a Mac user, I want a process line to start with the process name when it differs from the row name, so that I can tell an app's helpers apart.
28. As a Mac user, I want the number that put a row in its place to be bold, so that I see why it ranks high.

System processes

29. As a Mac user, I want processes of root and system users as rows with CPU and memory, so that I can see when macOS itself is the cause.
30. As a Mac user, I want system rows marked "system" and kept apart from my rows of the same name, so that I know which ones I can stop.
31. As a Mac user, I want `x` on a system row to only explain that it cannot be quit, so that nothing happens by mistake.

Sort, search and moving

32. As a Mac user, I want rows sorted by impact at start, so that both memory hogs and CPU hogs rise to the top.
33. As a Mac user, I want `s` to switch between impact, CPU and memory order and see the order's name, so that I can ask a narrower question.
34. As a Mac user, I want to move with the arrows or `j` and `k`, and jump with `g` and `G`, so that I can drive the list quickly.
35. As a Mac user, I want the screen to hold still for 5 seconds after I move, so that rows do not jump while I aim.
36. As a Mac user, I want the selection to stay on the top row until I move it, and then to follow my row, so that I keep my place.
37. As a Mac user, I want the selection to stay at the same position when my row disappears, so that the cursor does not jump away.
38. As a Mac user, I want to open and close rows with the arrows, `h`, `l` or `enter`, so that both habits work.
39. As a developer, I want `/` to filter by name, working folder and arguments, so that I find one session among many.
40. As a Mac user, I want a matching row to open and show every matching process, so that I do not have to expand it myself.
41. As a Mac user, I want `enter` to keep a filter and `esc` to clear it, so that I control when the full list returns.
42. As a Mac user, I want the header bars to show the whole Mac while I search, so that totals stay true.
43. As a new user, I want a short help line and a `?` box with all keys, so that I learn the tool inside it.

Tree view

44. As a developer, I want `tab` to switch between the grouped and tree views, so that I can see what started what.
45. As a developer, I want parents to show totals and a note with their own numbers, so that I find the heavy branch.
46. As a developer, I want the tree to start closed and a chain of single children to open in one step, so that deep trees stay short.
47. As a developer, I want branches sorted by total in the chosen order, so that the heavy branch is first.
48. As a developer, I want `left` on a leaf or closed line to go to its parent, so that I can climb the tree.
49. As a developer, I want `tab` to keep my selected app or process, so that I do not search for it twice.
50. As a developer, I want a search in the tree to show matches with their parents and hide other branches, so that I see where a match came from.

Quit and force quit

51. As a Mac user, I want `x` to quit an app the way Cmd+Q does, so that it can save or ask first.
52. As a developer, I want `x` on any other process to ask it to stop, so that it can clean up.
53. As a Mac user, I want `X`, or `f` in the quit box, to force quit after a second look, so that I can stop a stuck process.
54. As a Mac user, I want every quit confirmed with `y`, never with `enter`, so that I do not quit by accident.
55. As a Mac user, I want the box to show what will be quit, how much memory it frees and what is busy, so that I can decide.
56. As a developer, I want to quit a whole row or just one process in it, so that I can stop one session and keep the others.
57. As a developer, I want to quit one tree process or the whole branch under it, so that I can stop a runaway build.
58. As a Mac user, I want a row or branch quit to include processes hidden by search or "N more", so that "all" means all.
59. As a Mac user, I want only the processes listed in the box to be signalled, and only if they are still the same ones, so that a reused process number is never hit.
60. As a Mac user, I want "quitting…" and later "still running" marks, so that I know what happened.
61. As a Mac user, I want to be told at once when an app declines to quit, so that I can look at its window.
62. As a Mac user, I want `x` on something still running to offer force quit, so that the next step is obvious.
63. As a Mac user, I want `x` on one session never to force quit its sibling sessions, so that a mark on one line does not widen the next action.
64. As a Mac user, I want to quit helpers that an app left behind, so that I can free their memory.
65. As a Mac user, I want a short note when something was already gone or could not be quit, so that I am not left guessing.
66. As a developer, I want a warning before I quit the shell or terminal that runs `blf top`, so that I know the screen will close.
67. As a Mac user, I want `blf top` never to signal itself, so that a group quit does not end my session.

Screen, refresh and cost

68. As a Mac user, I want the numbers to refresh every 2 seconds, and every 10 seconds when the terminal has no focus, so that the view is live without wasting power.
69. As a Mac user, I want the list to wait while a confirm box is open, so that what I confirm does not change under me.
70. As a Mac user with a narrow terminal, I want less important parts to go first, so that name, memory and CPU stay readable.
71. As a Mac user with a short terminal, I want spacing to go before content, so that I still see many rows.
72. As a Mac user with a very small terminal, I want a "terminal too small" message, so that I do not read a broken layout.
73. As a Mac user, I want a failed read to show a note and keep running, so that one error does not end the session.
74. As a Mac user, I want `blf top` to use little CPU and memory, so that it is not one of the culprits.
75. As a blf maintainer, I want the release to keep cross-building without cgo, so that shipping stays the same.

## Implementation Decisions

### Command and modules

- The command is `blf top`. It takes no flags, reads no config and saves no state. Every run starts in the grouped view, sorted by impact.
- It is built with Go, bubbletea v2 and lipgloss v2. All styling goes through lipgloss.
- A new internal package holds the model, the rules and the view. The command package only wires it up. The implementer picks the package and type names.
- The model depends on three things that the command injects: a **process reader**, a **quit sender** and a **clock** with its timers. Grouping, tree building, sorting, search, selection, marks and quit rules live on the model's side of that line. They build and test on Linux.
- The macOS reader and sender are darwin-only. A stub for other systems keeps the Linux build and CI green.
- The command checks the platform and the user before it starts the TUI. On a non-macOS system it prints "blf top works on macOS only" and exits 1. With an effective user id of 0 it prints "run blf top without sudo" and exits 1.
- macOS calls use `purego` against the system libraries, plus `x/sys/unix` for sysctl. `CGO_ENABLED=0` stays. `go.mod` stays tidy, because the release runs `go mod tidy` and fails on a diff.
- `blf top` never uses sudo and has no mouse support. Colors are made for dark terminals only. They come from the same Catppuccin Mocha palette as the launcher.

### Reading processes

- The process list comes from the `kern.proc.all` sysctl: pid, parent, user, start time and short name.
- A process is **yours** when its effective user id (`Eproc.Ucred.Uid`) equals your effective user id. All others are **system** processes, including commands you started with `sudo` and setuid programs that run as another user.
- A process identity is its pid plus its start time.
- For your processes, CPU time and memory come from `proc_pid_rusage` flavor V0. Memory is the physical footprint. CPU time is in Mach ticks and must be converted with `mach_timebase_info`.
- Your processes also need the executable path, the arguments (`KERN_PROCARGS2`, only the first `argc` strings), the responsible process (`responsibility_get_pid_responsible_for_pid`) and the working folder (`proc_pidinfo` flavor 9, 2352 bytes, path at offset 152).
- Path, arguments and responsible process are read once and cached. The cache key is the identity plus the short name, so a process that replaced its program is read again. The working folder is read on every refresh.
- If the responsible-process symbol is missing, the reader still works and apps group by path only. Another missing symbol is a startup error.
- A process that fails to read is left out of that refresh.
- System processes are read with `ps`: user, CPU time, resident memory and the full, untruncated command line. Their executable path comes from `proc_pidpath`, which works for every user.
- `blf top` leaves its own `ps` process out of the list.
- CPU of a process is the change in its CPU time divided by the monotonic time between two samples, in cores. System rows use the same method on `ps` CPU time, never the `%cpu` column.
- A process with only one sample shows an ellipsis and counts as 0 CPU.
- Before the second CPU sample, the CPU bar is empty and its label shows an ellipsis in place of the percent and cores.
- A read that starts less than half a second after the last CPU sample keeps the old CPU numbers and the old baseline. This stops the read after a quit from showing noise.
- Whole-Mac CPU comes from `host_statistics` CPU load ticks over two samples. Total memory is `hw.memsize`. Used memory is app memory (internal minus purgeable) plus wired plus compressed, from `host_statistics64`. Swap is `vm.swapusage`. Pressure is `kern.memorystatus_vm_pressure_level`: 1 normal, 2 warning, 4 critical.
- `kernel_task` has no line, because `ps` does not list pid 0 for a normal user. The CPU bar still counts it.

### Refresh

- The interval is 2 seconds. Without terminal focus it is 10 seconds, and a read runs at once when focus returns. A terminal that does not report focus stays at 2 seconds.
- Every read includes `ps`. The next read is scheduled only after the previous one ends.
- The first two reads are about half a second apart, and both run `ps`.
- Any movement key (arrows up and down, `j`, `k`, `g`, `G`) freezes numbers and order for 5 seconds after the last such key. No read runs during the freeze, and one runs as soon as it ends. A read that finishes during a freeze is dropped.
- Open, close, sort and search still work on the frozen data.
- Reads pause while a confirm box is open, and a read that finishes then is dropped. Closing the box reads at once, unless a freeze is still running. Reads continue while the `?` box is open.
- A confirmed quit or force quit ends the freeze and reads at once.
- The only timers are the refresh timer and the freeze timer. There are no spinners or animations. The screen draws at most 15 frames per second.

### Grouped view rules

- An **app row** is keyed by app bundle, or by program name for processes outside any bundle. Your rows and system rows are always separate.
- A process whose executable is inside a `.app` belongs to the outermost `.app` in its path. Two bundles at different paths are two rows, even with the same name. The row name is the bundle name without `.app`.
- A process outside every `.app` joins an app's row when all of these hold: its executable is inside an `.xpc` or `.appex` bundle, its parent is `launchd`, and its responsible process is a different process whose executable is inside a `.app`.
- This membership is decided when the process first appears and kept for its life, so helpers stay in the app row after the app quits.
- A service that works for itself or for a non-app process gets a row under its program name.
- Apps in system folders, such as Dock, count like any other bundle.
- **Safari web apps.** A process of the system's `Web App.app` takes its row from its `--bundlepath` argument: one row per bundle, named after it. Its helpers follow their responsible process into that row. Without the argument, the row is the "Web App" bundle.
- Every other process of yours groups under its program name: the file name of its first argument, without a leading dash. When that argument has `": "`, only the part before it counts. With no arguments, the executable's file name is used.
- Parent and child with different names are not merged.
- **Script runners** are `node`, `python`, `ruby`, `bun` and `deno`. They are matched without regard to case or a trailing version number (`python3.12`, `Python`).
  - The script is the first argument that is not an option or an option's value. `bun run` and `deno run` skip the word `run`.
  - The row takes the script's file name without extension. `python -m` takes the whole module name.
  - The names `index`, `main`, `__main__`, `cli`, `app` and `server` take the script's folder name instead. A relative script is resolved against the working folder.
  - Inline code (`-c`, `-e`, `--eval`, `-p`) or no script keeps the program name.
  - This rule wins over a bundle named after the runner itself, such as `Python.app`, and those processes get SIGTERM. A runner shipped inside another app stays in that app's row.
- A **system** process is named after its executable's file name, with no script naming. This also applies to a system process inside an app bundle.
- A row with one process looks like any other row, has no count and has nothing to open.

### Notes and process lines

- The **owner** of a process is its highest ancestor below `launchd`. The note reads "under" plus the owner's row name. A process directly under `launchd`, or whose owner is in its own row, has no note.
- Each process line shows its note. A closed row shows it only when every process in it has the same owner name.
- System rows show a grey "system" note instead.
- When two of your app bundle rows have the same name, each shows the folder that holds its bundle, with `~` for home, as a grey note in place of the owner note. A Safari web app's bundle is its `--bundlepath`, not the system's `Web App.app`. Process lines keep their own notes. Every confirm box for such a row, or for one of its processes, shows the same folder, also on a narrow screen where the row note is hidden. A quit mark replaces the folder note like any other note.
- In the tree view, a line of your process that belongs to such a row starts its grey note with the same folder. Its confirm box, for the line alone or the branch under it, shows the folder too. A narrow screen may cut the note, but the box keeps the folder.
- In an open app bundle row, and for any process whose name differs from its row name, a process line starts with the process name, then the working folder, then the arguments. Other lines show folder, then arguments. Arguments exclude the program name. The home folder is written as `~`.
- A system process line shows the `ps` command line and no working folder.
- A narrow screen cuts arguments first, then the folder. The confirm box uses the same text.

### Sort and numbers

- `s` cycles impact, CPU, memory, then impact. The order's name shows as "sorted by impact", "sorted by CPU" or "sorted by memory".
- **Impact** is the larger of two shares: cores out of all cores, and memory out of all memory. Before the second CPU sample it uses memory only.
- Process lines and tree branches use the same order. The tree ranks by totals. Ties sort by name, then pid.
- In impact order, the number that set a row's rank is bold. In CPU or memory order, the sorted column's numbers are bold and its heading has the arrow. Impact order has no arrow.
- Rows show CPU as cores with one decimal under a CORES heading. Below 0.05 cores they show a dim dot. The number is yellow from 0.25 cores and red from 0.7.
- Memory under 1000 MB shows as whole MB. Above that it shows as GB with one decimal, with 1 GB equal to 1024 MB.
- A row memory bar is relative to the biggest row by memory in that view. Process lines use the same scale in a dimmer color.
- The CPU bar shows "43% · 5.2 of 12 cores". It is blue, yellow from 60% and red from 85%.
- The memory bar shows "15.2 / 24 GB". It follows pressure: its normal color, yellow for warning, red for critical. The pressure word is green, yellow or red. Swap has no color.

### Screen layout

- From top to bottom: a blank line, the two bars, the swap and pressure line, a blank line, the view line, a blank line, the column heading, the list, the help line.
- The view line shows "Grouped" and "Tree" with the active one underlined, and the sort name on the right. Both views have it.
- Both views share one column layout, taken from the tree mock: name, memory, memory bar, cores. The grouped heading says APP and the tree heading says PROCESS.
- The selected row has a lavender left marker and a highlighted background.
- The grouped view has a blank line between app rows. The tree view has none. Open process lines use tree guides.
- The list scrolls to keep the selection visible. When rows are hidden below, the last list line reads "↓ N more".
- Width:
  - Under 80 columns is narrow. The owner note and the row memory bar go, and long names are cut. The header uses short labels and shows the CPU percent only.
  - From 80 columns up, the name column takes the spare width, also above 96 columns.
- Height:
  - Under 30 lines there are no blank lines between app rows.
  - Under 16 lines the swap and pressure line and all spacer lines go.
- Under 50 columns or 12 lines the screen shows only "terminal too small". `q` and `ctrl+c` still exit.
- The help line lists move, open, quit, force quit, search, sort, view, exit and `? help`. A narrow screen drops entries from the end and always keeps `? help`.
- A bottom note replaces the help line, or the kept search text, until the next key press. That key also does its normal job.
- While a search is being typed, the search text stays. A note that arrives then waits, and shows after `enter` or `esc`. If several wait, the newest shows.

### Keys and selection

- Move: up, down, `j`, `k`. Top and bottom: `g`, `G`.
- Open and close: right, left, `l`, `h`, `enter`. `enter` toggles. Right never closes.
- In the grouped view, left on a process line or the "N more" line closes the row and selects it. In the tree view, left closes an open line. On a leaf or a closed line it goes to the parent.
- `enter`, right or `l` on "N more" shows the rest. Closing the row resets it to 5. `x` and `X` on that line do nothing.
- `tab` switches views. `s` sorts. `/` searches. `?` opens a centred box with all keys over the faded list, and `?` or `esc` closes it.
- `x` quits, `X` force quits. `q` and `ctrl+c` exit.
- In the `?` box and in a confirm box, only the keys of that box and `ctrl+c` act. In the `?` box, `q` also exits.
- The selection stays on the top position until the person moves it. After a movement key, open, close, `x`, `X` or `tab`, it follows the same app row or process. Sort and search do not start following.
- When the followed process moves into the hidden part of its row, it stays visible as an extra line above "N more".
- When the selected item disappears, the selection stays at the same position.
- On `tab`, a selection the person never chose stays on top. A followed app row selects its biggest process in the tree among those whose parent is outside the row, and opens parents to show it. A followed tree line selects its app row, or its process line if that row is open.
- Search text and each view's open lines survive `tab`.

### Search

- Search is a case-insensitive substring match on the row name, process name, working folder and arguments. System processes match on their `ps` command line.
- While typing, the search text replaces the help line. Letters go into it, backspace deletes, up and down move, `enter` keeps the filter, `esc` clears it. `tab` does nothing while typing.
- While a filter is kept, the help line shows the search text and "esc clear". `esc` in the list clears it.
- A row name match shows all the row's processes. Otherwise only matching processes show. A matching row with several processes opens, with no limit of 5. The person can still close it. Clearing the search restores the earlier open state.
- Row totals, quit targets and header bars always cover everything, not only matches.
- In the tree view, matches show with their parents opened, and other lines are hidden.
- With no match, the list says "no matches".

### Tree view

- Top-level lines are processes whose parent is `launchd` or is not in the list. `launchd` is a top-level system line with nothing under it.
- A parent's memory and cores columns are totals of itself and everything under it. A leaf shows its own numbers.
- A parent shows its own numbers in a note after its name: "own 647 MB · 0.4 cores". Below 0.05 cores it shows only the memory.
- A line's name is the program name, or the script name for a script runner. Parent names are bold.
- Your lines have a grey note with working folder, then arguments. System lines have a grey "system" note.
- All parents start closed. Opening a parent also opens the chain below while each process has exactly one child. Closing a line keeps the open state below it.
- Indent is 3 columns per level, and 2 when narrow. When narrow, the own note shows on the selected line only. The grey note is cut first, then the name. On a tight selected line, the grey note goes first, then the own cores, then the own note.

### Quit and force quit

- Every quit and force quit opens a confirm box, centred over the faded list. `y` confirms, `n` or `esc` cancels, `enter` does nothing. `f` in the quit box switches to the force quit box.
- The targets are fixed when the box opens. Before each send, the model asks the reader whether that identity is still the same process. A process that is gone or replaced is not signalled and counts as gone.
- Targets in the grouped view: an app row means all its processes, a process line means that process.
- Targets in the tree view: a leaf means that process. On a parent, `y` takes only that process and `a` takes it and everything under it. The box shows the count and memory for each choice. The force quit box offers the same two.
- A row or branch always includes processes hidden by search or "N more". Group and branch boxes count only your processes. Skipped system processes are not failures.
- `x` or `X` on a system row or system line only shows a bottom note that it cannot be quit.
- `blf top`'s own process is never a target. A group quit skips it. If nothing else is left, a bottom note says that `q` closes `blf top`.
- If the targets include an ancestor of `blf top`, such as its shell or terminal app, the box warns "This also closes blf top".
- The box shows the name, the process count, "frees about" the target memory, and, when targets use 0.25 cores or more, how many are busy right now, naming the busiest with its cores. The force quit box adds "Unsaved work will be lost".
- **Quit** of an app bundle row sends the macOS quit request only to the app itself: each target whose executable is in the row bundle's own `Contents/MacOS` folder, not in a nested helper app. With two copies running, each gets it. For a Safari web app, the app itself is the `Web App` process whose `--bundlepath` is the row's bundle. Helpers get nothing.
- Quit of a row with no such app process, such as helpers left behind, sends SIGTERM to all targets.
- Quit of one process line, or of a tree branch, applies the rule per process: an app itself gets the quit request, every other process gets SIGTERM. Program rows always get SIGTERM.
- **Force quit** sends SIGKILL to every target. `blf top` never force quits on its own.

The quit request, from the research prototype:

- It is the Apple event with class `aevt` and id `quit`, addressed to the pid (`kpid`), built and sent with `AECreateDesc`, `AECreateAppleEvent` and `AESendMessage` from CoreServices through `purego`.
- It is sent with wait-for-reply, "do not prompt for consent" (send mode `0x3 | 0x20000`) and a 5 second timeout in ticks of 1/60 s. The reply error is the `errn` parameter.
- It needs no AppKit, run loop or main thread. Each send runs in its own `tea.Cmd`. Do not check permission before sending.
- The event descriptor is 12 bytes, because the system header packs it to 2 bytes:

```go
type aeDesc struct {
	typ    uint32
	handle [2]uint32
}
```

| Reply | Meaning | What `blf top` does |
| --- | --- | --- |
| 0 | accepted | keeps "quitting…" until the process list drops it |
| -128 | refused | bottom note such as "Safari did not quit. Check its window.", and marks "still running" at once |
| -1712 | no answer | marks "still running", sends nothing more |
| -600 | not an app | sends SIGTERM if the same process is alive, otherwise success |
| other | error | bottom note |

### After a confirm

- Each signalled process gets a "quitting…" mark. The mark replaces its owner or grey note and shows on its line in both views.
- If it is still alive about 5 seconds after the send, the first read after that marks it "still running", in yellow. This is the last note cut on a narrow screen.
- A row or tree branch shows a mark only if that row or branch was what was quit, and only while a signalled process is alive. "still running" wins over "quitting…".
- If a quit parent is gone from the tree, each surviving child shows its own mark.
- `x` on a "still running" item opens its Force Quit box. `x` on a "quitting…" item shows a note that it is already quitting. `X` always opens the Force Quit box.
- The process list decides when a line goes. A reply never removes it.
- Targets that were already gone count as success, with a short note. If some signals fail or are refused, the others still go, and one note says how many did not quit.

### Failures

- A failed read keeps `blf top` running with a bottom note. If `ps` fails, system rows are left out of that screen. A missing total shows `?`. If the process list itself fails, the last screen stays.

### Cost

- Focused and untouched, `blf top` uses less than 3.5% of one core, `ps` included, and less than 50 MB of memory. The terminal's own drawing cost is not counted.
- The prototype measured 2.99% to 3.16% and 12 to 27 MB. About two thirds of the CPU cost is `ps`.

### Where the mocks differ

The mocks fix the look. These later decisions replace parts of them:

- There is no load number and no "other users and system" line.
- The CPU column is headed CORES and shows a bare number or a dot.
- The grouped view uses the tree mock's column widths and has the view line.
- The help line keys and the box texts follow this spec.
- Process line text and grey notes follow this spec. The mock texts and numbers are made up.
- Only variant B of the layout mock counts.

## Testing Decisions

- A good test drives keys, window sizes, focus messages, reads and time into the model, then checks the screen text, the styles that carry meaning, and the calls the quit sender received. It does not check internal structs.
- The one main seam is the whole `blf top` model with a fake process reader, a fake quit sender and a fake clock. Grouping, names, tree, sort, search, selection, freeze, refresh timing, boxes, marks and every quit rule are tested through it. These tests run on Linux and macOS and never sleep.
- The fake sender covers both the quit request and signals, so no model test touches a real process.
- The macOS reader gets a small darwin-only test against the test process and child processes it starts: identity, footprint, CPU converted to cores for a busy child, arguments, working folder, parent, and a new name after a child replaces its program.
- The macOS sender gets a darwin-only test that only targets its own children: SIGTERM, SIGKILL, and the "not an app" reply for a plain child.
- No test sends anything to a process it did not start.
- The command's platform and root checks are tested with the operating system and user id passed in, as the `copy-ref` command does for the operating system.
- Prior art: the model tests of `blf beads`, which send messages to the model and read the result, and the command tests that inject dependencies.

## Verification

This project has no gx server, web UI or flow catalog. "Flows: none" applies to every entry. Checks
are Go tests, commands, and a live run in a `tmux` session of a fixed size.

New scenarios to write, each as a named fake data set with tests in the new package. The test names
below are the ones to create, and each can print its rendered frame with `-v`:

- `TestHeader`, `TestGrouping`, `TestSystemRows`, `TestSortSearchKeys`, `TestTree`, `TestQuit`, `TestRefresh`, `TestLayout`.
- `TestMockStates` with the subtests `top-grouped`, `top-grouped-quit`, `top-tree-closed`, `top-tree-open`, `top-tree-narrow-chain` and `top-tree-quit`.
- A cost script, kept with the package, that runs the built binary in a pseudo-terminal of 96x30 for 60 seconds, sends no focus events, quits it with `q`, and reports the CPU time of the binary and its children and its peak memory.

Live runs may quit only processes that the check started itself. For this, build a tiny program that
sleeps, under the unique name `blftop-victim`, in a temporary folder.

Starting and the header (stories 1 to 10)

- Flows: none.
- `go test ./internal/... -run 'TestHeader'` exits 0. It covers the first screen, including the empty CPU bar labelled with an ellipsis, the process ellipsis, bar texts and every warning color.
- Command tests for a non-macOS system and for user id 0 expect the two messages and exit code 1.
- `go run . top --help` exits 0 and lists no flags other than help.
- Live: start `blf top` in `tmux` at 96x30. Within 2 seconds the screen has both bars, swap, pressure and CPU numbers. `q` ends it, and so does `ctrl+c` on a second run.

Grouped view (stories 11 to 28)

- Flows: none.
- `-run 'TestGrouping'` covers bundles, helpers, web apps, same-named app rows and their folder notes (with a web app and a normal app of the same name), the split between your and system processes by effective user id, program names, script runners, owner notes, counts, process line text, "N more" and bold numbers.
- Mock look: state `Normal, one row selected`.
- Live: start two `blftop-victim` processes from different folders. Search for the name. One row shows count 2, and its lines show both folders.

System processes (stories 29 to 31)

- Flows: none.
- `-run 'TestSystemRows'` covers separate rows, the note, `ps` CPU deltas, the left-out `ps` child, and `x` with no sender call.
- Live: a row marked "system" is listed, and `x` on it only shows a note.

Sort, search and moving (stories 32 to 43)

- Flows: none.
- `-run 'TestSortSearchKeys'` covers the three orders, the freeze with the fake clock, selection rules, all keys, search, the help line, notes that wait while a search is typed, and the `?` box.
- Live: press `s` twice and `?`, and capture each screen.

Tree view (stories 44 to 50)

- Flows: none.
- `-run 'TestTree'` covers totals, own notes, folder notes for same-named apps, chain opening, order, `left`, `tab` selection and tree search.
- Mock look: states `At start: all parents closed`, `96 columns, some branches open` and `60 columns, a long chain open`.

Quit and force quit (stories 51 to 67)

- Flows: none.
- `-run 'TestQuit'` covers every target rule, each reply code, identity checks, marks, notes, the folder in the box for same-named apps (in both views, with a web app and a normal app of the same name), the warning and the self skip.
- `go test ./...` on macOS runs the darwin sender test.
- Mock look: states `After pressing x (kill confirmation)` and `After pressing x on a parent`.
- Live: search for `blftop-victim`, quit one process line with `x` and `y`, and check with `pgrep` that exactly one is gone. Force quit the other with `X` and `y`. Quit no other process.

Screen, refresh and cost (stories 68 to 75)

- Flows: none.
- `-run 'TestRefresh|TestLayout'` covers both intervals, focus return, paused reads, failed reads, and widths and heights on both sides of 50, 80, 12, 16 and 30.
- Live: resize the `tmux` window to 60x30, 96x14 and 40x10, and capture each.
- The cost script reports under 3.5% of one core and under 50 MB.
- `CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ./...`, the same with `arm64`, and `CGO_ENABLED=0 GOOS=linux go build ./...` all exit 0.
- `go mod tidy` leaves no diff.

**Mock states**

Each line names its `TestMockStates` scenario after the width.

The map has no stored mock, so the paths are `branch:path`. Read one with `git show <branch>:<path>`
into a temporary file. Differences listed under "Where the mocks differ" are expected.

Each `TestMockStates` subtest renders with a fixed true-color profile and writes the frame, ANSI codes
included, to a file. With `-v` it logs the file's path. The check compares that file, or the output of
`tmux capture-pane -e -p` from a live run, with the mock state, including colors and bold.

- `prototype/top-layout-mocks:docs/prototypes/top-layout/blf-top-layouts.html` (`#v=B`), state `Normal, one row selected`, width 96, `top-grouped`, parts: header bars, swap and pressure line, column heading, app rows, process count, memory bars, selected open row, process lines with guides, "N more" line, help line.
- `prototype/top-layout-mocks:docs/prototypes/top-layout/blf-top-layouts.html` (`#v=B`), state `After pressing x (kill confirmation)`, width 96, `top-grouped-quit`, parts: faded list, centred red box, title with name, count and memory line, busy line, confirm button, force quit and cancel keys.
- `prototype/top-tree-view:docs/prototypes/top-tree/blf-top-tree.html`, state `At start: all parents closed`, width 96, `top-tree-closed`, parts: header, view line, column heading, closed parent arrows, bold parent names, own notes, total columns, memory bars, "↓ N more" line, help line.
- `prototype/top-tree-view:docs/prototypes/top-tree/blf-top-tree.html`, state `96 columns, some branches open`, width 96, `top-tree-open`, parts: tree guides, open arrows, selected line, grey notes, "system" note, own notes, colored cores.
- `prototype/top-tree-view:docs/prototypes/top-tree/blf-top-tree.html`, state `60 columns, a long chain open`, width 60, `top-tree-narrow-chain`, parts: short header labels, 2-column indent, no memory bar, own note on the selected line only, cut grey notes.
- `prototype/top-tree-view:docs/prototypes/top-tree/blf-top-tree.html`, state `After pressing x on a parent`, width 96, `top-tree-quit`, parts: faded list, centred red box, title, `y` choice with memory, `a` choice with count and memory, force quit and cancel keys.

## Out of Scope

- Linux and other systems. They get only the "macOS only" message.
- Energy, disk, network and GPU use.
- Quitting or force quitting other users' or root processes. No sudo.
- History, recording and trend lines.
- Plain-text or JSON output.
- Flags, config settings, saved view or sort, and a changeable refresh interval.
- Light terminal colors and mouse support.
- A load average.

## Further Notes

- Branches to read while building. All are local branches of this repository. They hold throwaway code: take facts and call details from them, and write the product code fresh.
  - `research/top-process-data`: `docs/research/top-process-data.md` and its probes. Data sources, struct layouts and costs.
  - `research/top-quit-request`: `docs/research/top-quit-request.md` and its probes, with the full Apple event code and throwaway test apps.
  - `research/top-app-helpers`: `docs/research/top-app-helpers-probe/`. The helper rule.
  - `prototype/top-running-cost`: `docs/prototypes/top-running-cost/`. A working reader and the cost measurement.
  - `prototype/top-layout-mocks` and `prototype/top-tree-view`: the approved mocks and their generators.
- Known limits, accepted:
  - The responsible-process call is a private macOS symbol and can change in a release.
  - The footprint may not match Activity Monitor's memory column exactly.
  - Used memory is not the sum of the rows. System rows use resident memory, which is often lower than a footprint.
  - The quit request was tested on throwaway apps only. The person tries real apps and web apps after the build.
  - Intel Macs were built for but not run.
  - Helpers that were already orphaned when `blf top` started may show under their own program name.
- The README should gain a short `blf top` entry.

## Self-decided design questions

1. **Which column layout does the grouped view use?** The tree mock's. The tree ticket asked for the same columns, it is the later approval, and `tab` then moves nothing sideways.
2. **How is a program named when its first argument is unusual?** Drop a leading dash and anything from `": "` on, and fall back to the file name. Login shells and renamed process titles then group with their program.
3. **How is a runner's script found?** Skip options and their values and the word `run`, keep `-m` module names whole, and treat inline code as no script. This follows the naming rules without guessing from option values.
4. **Does the script rule win for a runner shipped inside an app?** Only for the runner's own bundle. Ticket 03 puts processes shipped inside an app in that app's row.
5. **Which bundle wins for nested apps, and what keys a row?** The outermost bundle, keyed by path. Nested helper apps belong to their parent app, and two installs stay separate so a quit hits the right one.
6. **How is a system process named?** By its executable's file name. A `ps` command line cannot be split into arguments safely when paths hold spaces.
7. **How long is app membership kept?** For the life of the process. Helpers left behind then stay in the row the quit flow expects.
8. **What is the app itself for a Safari web app?** Its `Web App` process, matched by `--bundlepath`. Its executable is not inside the row's bundle, so the general rule would never match.
9. **What about a program that replaces itself?** The cache also keys on the short name, so the row name does not go stale.
10. **CPU numbers right after an early read?** Keep the old ones under half a second. A tiny window gives noisy numbers.
11. **Reads that finish during a freeze or box?** Drop them. The screen must not change then.
12. **Does a confirmed quit end the freeze?** Yes. The decision to refresh at once is more specific than the freeze.
13. **What does the owner comparison use, and when is there no note?** Owner names. A process directly under `launchd` has none.
14. **Which numbers are bold in CPU and memory order?** The sorted column's.
15. **Memory units and bar scale?** Binary units as in the mocks, and bars relative to the biggest row.
16. **Spacing and widths between the decided sizes?** From 80 columns the name column flexes. Under 80 both the owner note and the bar go. Under 16 lines spacer lines go too.
17. **What happens to a followed process that drops behind "N more"?** It stays visible as an extra line, so the selection is never hidden.
18. **`x` on "N more"?** Nothing. It names no clear target.
19. **`x` on a "quitting…" item?** A note only. A second quit request gets a refusal reply, which would read as "did not quit".
20. **What does the second `x` on a "still running" item target?** The normal Force Quit box of that item, with its current processes.
21. **When does "still running" appear?** At the first read after 5 seconds, so no extra timer is needed.
22. **`x` on a system tree line with your processes under it?** A note only. System lines cannot be quit, and your processes can be picked one by one.
23. **What triggers the "closes blf top" warning?** A target that is an ancestor of `blf top`. That also stays quiet under a terminal multiplexer, where quitting the terminal does not end the session.
24. **Selecting only `blf top` itself?** A note that `q` closes it.
25. **Keys in boxes, while typing, and after a bottom note?** Boxes take only their own keys and `ctrl+c`, plus `q` in the `?` box. `tab` is ignored while typing. The key that clears a note still acts.
26. **How does a kept filter show, and an empty result?** The help line shows the text with "esc clear", and the list says "no matches".
27. **What if a macOS symbol is missing, or the process list fails?** Group by path without the responsible symbol, stop at startup for other symbols, and keep the last screen when the list fails.
28. **Is the real quit sender tested?** Yes, against the test's own children only. It covers the signal paths without risk to other processes.
29. **How is the cost limit checked after the build?** With a script like the prototype's, which counts the `ps` children too.
