# background-image

Renders the date, a two-month calendar with today highlighted, the time in
configurable zones and a daily quote onto the X root window, once per
monitor. A user systemd timer re-renders it every 10 seconds by default.

```
Wed 2026-12-23 12:50:31
---------
    December 2026             January 2027
Su Mo Tu We Th Fr Sa      Su Mo Tu We Th Fr Sa
       1  2  3  4  5                      1  2
...
---------
12-23 12:50:31 ICT   12-23 00:50:31 EST
---------
To Lengthen Thy Life, Lessen Thy Meals.
                -- Benjamin Franklin
```

The months are split by a short 1px line, centred in the gap between them
and three text lines tall (drawn, so the text sample above cannot show it).

## Install

```sh
go install github.com/joncbenderkh/background-image@latest
background-image -install     # writes and starts ~/.config/systemd/user/background-image.{service,timer}
```

The service needs `DISPLAY` and `XAUTHORITY` in the user manager's
environment (LightDM imports them; otherwise run
`systemctl --user import-environment DISPLAY XAUTHORITY` from the window
manager's startup).

### Replacing clock.sh

Both would repaint the root window every 10 seconds and fight over it, so
retire the old loop when installing:

1. Delete `exec_always --no-startup-id ~/.local/bin/clock.sh` from
   `~/.config/i3/config`.
2. Stop the running loop: `pkill -f '\.local/bin/clock\.sh'`.

### Uninstall

```sh
systemctl --user disable --now background-image.timer
rm ~/.config/systemd/user/background-image.{service,timer}
systemctl --user daemon-reload
```

Then restore the `clock.sh` line in the i3 config if going back.

## Daily quote

The bottom section is one random quote a day from
[dummyjson](https://dummyjson.com/docs/quotes), fetched the first time the
wallpaper renders after local midnight and cached in
`~/.local/state/background-image/quote.json`. While the API is unreachable,
the previous quote stays up and the fetch is retried every 5 minutes. If
that state directory cannot be written, no quote is fetched at all and every
run logs a warning until it is fixed. Outside systemd, without
`XDG_RUNTIME_DIR`, the run lock lives there too, so an unwritable state
directory then stops the wallpaper from updating at all.

Upgrading from the fortune version: the old `fortune` settings are gone; a
disabled fortune does not carry over, so set `enabled: false` under `quote`
if you want no quote fetched from dummyjson. The old `fortune.txt` in the
state directory can be deleted.

## Configure

Copy [`config.example.yaml`](config.example.yaml) to
`~/.config/background-image/config.yaml` and edit it. Colors, font and font
size, timer interval, week start, time zones and the quote (on/off, API URL,
wrap width) are all settable; leave out any key to keep its default. Keys
that match no setting are ignored with a warning on every run. After
changing `interval`, run `background-image -install` again.

Durations need a unit (`interval: 10s`, not `10`). Quote hex colors
(`foreground: "#e0e0e0"`), since `#` starts a YAML comment.

Upgrading from a TOML config: `config.toml` is no longer read (a warning
says so while it is the only config file); rewrite its settings in
`config.yaml` following the example.

Other flags: `-o out.png [-size 1920x1080]` renders to a file instead of the
root window, `-config PATH`, `-version`.

## License

GPL-3.0-or-later.
