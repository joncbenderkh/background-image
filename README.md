# background-image

Renders the date, a two-month calendar with today highlighted, the time in
configurable zones and a short fortune onto the X root window, once per
monitor. A user systemd timer re-renders it every 10 seconds by default.

```
Wed 2026-12-23 12:50:31

---------

    December 2026         January 2027
Su Mo Tu We Th Fr Sa  Su Mo Tu We Th Fr Sa
       1  2  3  4  5                  1  2
...

---------

12-23 12:50:31 ICT   12-23 00:50:31 EST

---------

I'm successful because I'm lucky.  The harder I work, the luckier I get.
```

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

## Configure

Copy [`config.example.toml`](config.example.toml) to
`~/.config/background-image/config.toml`. Colors, font, timer interval, week
start, time zones and the fortune (on/off, source, length, rotation) are all
settable. After changing `interval`, run `background-image -install` again.

Other flags: `-o out.png [-size 1920x1080]` renders to a file instead of the
root window, `-config PATH`, `-version`.

## License

GPL-3.0-or-later.
