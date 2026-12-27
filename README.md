<p align="center">
  <img src="assets/hero.svg" alt="Subnetting: see the network behind the address" width="900">
</p>

<p align="center">
  An IPv4 and IPv6 subnet calculator for the terminal that explains, draws, and checks networks.
</p>

<p align="center">
  <a href="https://github.com/ppp16bit/subnetting/actions/workflows/ci.yml"><img src="https://github.com/ppp16bit/subnetting/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/ppp16bit/subnetting?color=39c5cf" alt="Go version">
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#examples">Examples</a> ·
  <a href="#interactive-mode">Interactive mode</a> ·
  <a href="#command-line-reference">Command line</a> ·
  <a href="#development">Development</a>
</p>

![Typing a network, then opening the learning, binary, subnet, and map windows](screenshots/demo.gif)

## Features

| | |
| --- | --- |
| **Live results** | IPv4 and IPv6 details as you type, with exact counts up to 2¹²⁸ |
| **Explanations** | Step-by-step calculation, and the bitwise AND behind it |
| **Subnet splitting** | Equal-size subnets with paging, even for `::/0` into `/128` |
| **Network map** | Your machines drawn by subnet, with address mistakes marked |
| **Device inspector** | Gateway and reachable machines for each device |
| **Script friendly** | Styled output on a terminal, plain text in pipes |

## Install

Requires [Go](https://go.dev/dl/) 1.26.3 or later.

```sh
git clone https://github.com/ppp16bit/subnetting.git
cd subnetting
make install
```

This installs `~/.local/bin/subnetting`. If the command is not found, add the
directory to your `PATH`:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

To install elsewhere, use `make install INSTALL_DIR=/path`. To try the program
without installing it, use `make run`.

## Examples

### Split a network

```sh
subnetting 192.168.1.0/24 --split /26
```

<img src="assets/cli.svg" alt="Styled output with the details of 192.168.1.0/24 and its four /26 subnets" width="760">

### Page through a large IPv6 split

```console
$ subnetting 2001:db8:1234::/48 --split /64 --limit 3 --plain
Address family:      IPv6
Provided IP:         2001:db8:1234::
Prefix:              /48
Network:             2001:db8:1234::/48
First address:       2001:db8:1234::
Last address:        2001:db8:1234:ffff:ffff:ffff:ffff:ffff
Total addresses:     1208925819614629174706176

Total subnets:       65536
Addresses per subnet: 18446744073709551616
0  2001:db8:1234::/64
1  2001:db8:1234:1::/64
2  2001:db8:1234:2::/64
More subnets available; continue with --offset 3
```

### Use it in a script

Output is plain `label: value` text when piped:

```console
$ subnetting 192.168.1.0/24 | awk -F': +' '/^Broadcast/ {print $2}'
192.168.1.255
```

### Solve an exercise

> *pc1 is 192.168.1.10/26, pc2 is 192.168.1.63/26, and srv is 192.168.1.70/26.
> Who can talk to whom?*

1. Run `subnetting` and press `T` to open the map.
2. Press `Tab` to reach the device list, and type:

   ```text
   pc1=192.168.1.10/26, pc2=192.168.1.63/26, srv=192.168.1.70/26
   ```

3. Press `Enter`, then `I` to inspect each machine with the arrow keys.

The map puts `srv` in a different subnet, so `pc1` needs a router to reach it.
It also marks `pc2`: 192.168.1.63 is the broadcast address of its subnet.

![Inspecting each machine on the map, with an animated drawing for each type of device](screenshots/inspect.gif)

## Concepts

### What the prefix does

Each bit added to the prefix doubles the number of subnets and halves their size.

<img src="assets/prefix.svg" alt="192.168.1.0 shown as one /24, two /25, and four /26 subnets" width="900">

### When traffic needs a router

Machines in the same subnet reach each other directly. Traffic to another subnet
goes through the router.

<img src="assets/routing.svg" alt="pc1 reaches pc2 directly, but reaches srv through the router" width="900">

### Small IPv4 networks

- `/31` has two usable addresses and no broadcast address, following
  [RFC 3021](https://www.rfc-editor.org/rfc/rfc3021) for point-to-point links.
- `/32` is a single host: one usable address and no broadcast address.

## Interactive mode

Run `subnetting` and type a network such as `192.168.1.0/24` or `fd00:1::/64`.

| Key | Action |
| --- | --- |
| `L` | Toggle the learning panel |
| `Ctrl+B` | Toggle the binary panel (`B` also works once an IPv4 address is typed) |
| `S` | Toggle subnet splitting |
| `T` | Toggle the network map |
| `I` | Inspect a machine on the map |
| `X` | Toggle expanded IPv6 addresses in the learning panel |
| `M` | Toggle animation |
| `?` | Toggle keyboard help |
| `Tab` / `Shift+Tab` | Move between the fields of the open windows |
| `Esc` | Leave the device list or inspector; otherwise quit |
| `Q` / `Ctrl+C` | Quit (`Q` is text in the device list) |

<details>
<summary>Scrolling and paging keys</summary>

| Key | Action |
| --- | --- |
| `↑` / `↓` | Scroll the focused subnet list, or choose a machine while inspecting |
| `←` / `→` | Go to the previous or next subnet while inspecting |
| `PgUp` / `PgDn` | Scroll, or change page when the subnet list is focused |
| `Home` / `End` | First or last page when the subnet list is focused |
| `Ctrl+↑` / `Ctrl+↓` | Scroll one line |

</details>

### Network map

Without devices, the map draws the current network with example machines. With
subnet splitting open, it draws the first subnets of the split.

- Separate devices with commas or spaces. Names are optional: `name=IP/prefix`.
- A device without a prefix length uses the one from the network above, or from
  the open split.
- The name selects the drawing: `router`, `srv`, `printer`, `phone`, `wifi`, and
  similar. Any other name is a computer.
- The map marks network and broadcast addresses, repeated IPs, machines outside
  the network, and subnets that overlap.

The map has one central router and draws up to 12 subnets. Devices are not saved
when you quit.

## Command-line reference

```text
subnetting [options] [IP/CIDR]
```

| Option | Purpose |
| --- | --- |
| `--split /PREFIX` | Split into equal-size child prefixes |
| `--offset INTEGER` | First child to show, starting at 0 |
| `--limit INTEGER` | Children to show, 1–1000 (default 20) |
| `--expanded` | Print IPv6 addresses in full |
| `--plain` | Print plain text, even to a terminal |
| `--color=auto\|always\|never` | Color mode; `always` also keeps the styled layout in pipes |
| `--no-motion` | Start interactive mode without animation |
| `-h`, `--help` | Show help |

Colors follow your terminal's palette. In `auto` mode, a non-empty `NO_COLOR`
environment variable disables them.

## Gallery

<details>
<summary>IPv4</summary>

![Network details for 192.168.1.0/24](screenshots/ipv4-network-details.png)
![Step-by-step explanation of 192.168.1.0/24](screenshots/ipv4-learning.png)
![IPv4 address, mask, and network in binary](screenshots/ipv4-binary.png)
![Subnets of 192.168.1.0/24](screenshots/ipv4-subnet-splitting.png)
![Network map with three subnets and a machine marked for using a broadcast address](screenshots/network-map.png)

</details>

<details>
<summary>IPv6</summary>

![Network details for fd00:1::/64](screenshots/ipv6-network-details.png)
![Step-by-step explanation of fd00:1::/64](screenshots/ipv6-learning.png)
![Expanded addresses and 128-bit masking](screenshots/ipv6-expanded-and-binary.png)
![The /64 subnets of fd00:1::/48](screenshots/ipv6-subnet-splitting.png)

</details>

## Development

| Command | Purpose |
| --- | --- |
| `make run` | Run the application |
| `make build` | Build `bin/subnetting` |
| `make test` | Run all tests |
| `make vet` | Run `go vet` |
| `make fmt` | Format the code |
| `make install` / `make uninstall` | Install or remove the command |
| `make clean` | Remove `bin/` |

```text
cmd/subnetting     entry point
internal/network   address calculations, independent of any interface
internal/cli       arguments and command-line output
internal/ui        interactive interface, styled output, and animation
```

Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss).
