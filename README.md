# background-image

Renders the date, a two-month calendar with today highlighted, the time in
configurable zones and a daily quote onto the X root window, once per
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
To Lengthen Thy Life, Lessen Thy Meals.
                -- Benjamin Franklin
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

## Daily quote

The bottom section is one random quote a day from
[dummyjson](https://dummyjson.com/docs/quotes), fetched the first time the
wallpaper renders after local midnight and cached in
`~/.local/state/background-image/quote.json`. While the API is unreachable,
the previous quote stays up and the fetch is retried every 5 minutes.

## Configure

Copy [`config.example.toml`](config.example.toml) to
`~/.config/background-image/config.toml`. Colors, font, timer interval, week
start, time zones and the quote (on/off, API URL, wrap width) are all
settable. After changing `interval`, run `background-image -install` again.

Other flags: `-o out.png [-size 1920x1080]` renders to a file instead of the
root window, `-config PATH`, `-version`.

## License

GPL-3.0-or-later.
