<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/header-dark.png">
  <img src="assets/header-light.png" alt="One UI 9 for the Redmi Pad Pro 5G and POCO Pad 5G. The front of the tablet with the One UI 9 lock screen, and its back with two round cameras behind it." width="100%">
</picture>

# One UI 9 for the Redmi Pad Pro 5G

The complete One UI 9 system from the Galaxy Tab S9 5G, running on Xiaomi's tablet with Monsoon, a Linux 6.6 kernel made for it.

**[Download Public Release 1](https://drive.google.com/file/d/1JCFsOY2rbRuUUB1PmCssF8R8XThqgbaO/view?usp=sharing)** &nbsp; or read [how to install it](#install) first.

> [!IMPORTANT]
> Only for the **5G** models, code name `ruan`. The Wi-Fi models (`dizi`) cannot run it, and the installer stops on them.

| | |
|---|---|
| **System** | One UI 9, Android 17, December 2026 security patch |
| **Tablets** | Redmi Pad Pro 5G and POCO Pad 5G |
| **Kernel** | Monsoon, Linux 6.6.166 |
| **Installer** | Windows, Linux and macOS, everything in one download |

## What you get

**A Galaxy tablet interface.** Samsung's home screen, quick panel, lock screen, Settings and apps, with your Samsung account.

**A tablet that makes calls.** SIM calls with Samsung's own call screen, 4G and 5G data, and calls through Bluetooth headphones. When you
dial, you choose between the tablet's SIM and your paired Galaxy phone.

**Samsung Camera.** Photos and video on both cameras, with filters, tap to focus, zoom, flash and all photo shapes.

**Dolby Atmos.** Its own app, with sound profiles and an equaliser.

**Extras in Settings > Ruan Fixes.** Later fixes arrive here without a computer. It also holds the switches for the Redmi pen and Classic DeX.

<table>
<tr>
<td width="50%"><img src="assets/ui/home.jpg" alt="One UI 9 home screen with the taskbar"></td>
<td width="50%"><img src="assets/ui/quick-panel.jpg" alt="Quick panel open on the right side of the screen"></td>
</tr>
<tr>
<td>Home screen and taskbar</td>
<td>Quick panel</td>
</tr>
<tr>
<td><img src="assets/ui/lock-player.jpg" alt="Lock screen with a clock and a music player"></td>
<td><img src="assets/ui/settings.jpg" alt="Settings, open on the Connections page"></td>
</tr>
<tr>
<td>Lock screen with the player</td>
<td>Settings</td>
</tr>
</table>

### DeX, two ways

Turn the tablet into a small desktop, with apps in windows you can move and resize. Both modes have their own button in the quick panel.

<table>
<tr>
<td width="50%"><img src="assets/ui/dex-modern.jpg" alt="Modern DeX: Settings and Calculator in windows above the One UI taskbar"></td>
<td width="50%"><img src="assets/ui/dex-classic.jpg" alt="Classic DeX: the same windows above a desktop taskbar with navigation buttons, search, status icons and a clock"></td>
</tr>
<tr>
<td><b>Modern DeX</b> keeps your home screen and taskbar</td>
<td><b>Classic DeX</b> has a desktop taskbar, like on older Galaxy tablets</td>
</tr>
</table>

### About this tablet

<table>
<tr>
<td width="50%"><img src="assets/ui/about.jpg" alt="About tablet page in Settings, with personal numbers hidden"></td>
<td width="50%"><img src="assets/ui/software.jpg" alt="Software information: One UI 9.0, Android 17, kernel 6.6.166 Monsoon"></td>
</tr>
<tr>
<td>About tablet (personal numbers hidden)</td>
<td>One UI 9.0, Android 17, Monsoon kernel</td>
</tr>
</table>

## Know before you install

This is the first public release. These things are limited today:

| Feature | Today |
|---|---|
| **Wi-Fi calling** | Works on Jio, but can drop out for a while. Other networks are not confirmed |
| **Camera** | Night, portrait, panorama and Pro modes are not available |
| **Double tap to wake** | Misses some taps. The power button always works |
| **DeX** | Both modes work on the tablet's own screen. Use with an external monitor is not tested |
| **Quick Share, Second screen, Game Booster, Redmi pen** | Included, but not fully tested on One UI 9. [Tell us](../../issues) how they work for you |
| **Samsung Wallet, Secure Folder and some banking apps** | Expect them not to work: the bootloader is unlocked |

## Install

> [!WARNING]
> A first install **erases the tablet**. Copy off everything you want to keep.

**You need**

- a tablet with its **bootloader unlocked** through Xiaomi's official method
- the right system on it to start from, see the table below
- a computer with about 15 GB free, a USB data cable, and more than 50% battery

**Do I need the stock ROM first?**

| On the tablet now | Do this |
|---|---|
| **HyperOS 3** (version starts with OS3.0) | Install directly |
| **One UI 8.5 from this project** | Install directly. It is still a first install, so it erases the tablet |
| **Older HyperOS, another custom ROM, or not sure** | Install Xiaomi's official HyperOS 3 fastboot ROM first, with `flash_all` and never `flash_all_lock` |

One UI uses the modem software and other low-level files that HyperOS 3 leaves on the tablet, so they have to be the right version.

**Steps**

1. [Download the zip](https://drive.google.com/file/d/1JCFsOY2rbRuUUB1PmCssF8R8XThqgbaO/view?usp=sharing) and unpack all of it into a normal folder.
2. Start the installer: `Installer-Windows.exe`, `./installer-linux`, or on a Mac `./installer-mac-apple-chip` or `./installer-mac-intel`.
3. Switch the tablet off, hold **Volume down + Power** until **FASTBOOT** appears, and connect it.
4. Choose **1, Check only**. It changes nothing and tells you whether your tablet is ready.
5. Choose **2, Install**, and type `ERASE` to confirm.
6. Leave the cable connected until the installer says Android has started. The first start can take 10 minutes.

<details>
<summary>Check the download yourself (optional)</summary>
<br>

The installer checks its files before it writes anything. To check the zip as well, compare its SHA-256:

```
688dd6ba2846fb1c73190db6d31747d0add006d974485b901af419d2bc6d96c5
```

Windows: `certutil -hashfile OneUI9-ruan-Public-Release-1.zip SHA256`. Linux: `sha256sum` and the file name. Mac: `shasum -a 256` and the file name.

</details>

Set the tablet up, then restart it once. Root (Magisk) is included and works after that restart.

### Made to be safe to repeat

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/safety-dark.png">
  <img src="assets/safety-light.png" alt="The installer writes the One UI system, the Monsoon kernel, vbmeta, dtbo and, on a first install, your data. It never touches the bootloader, modem software, IMEI and calibration, or partition layout." width="100%">
</picture>

Before it writes anything, the installer checks the download, the tablet model, the battery, the bootloader and the USB connection. If a
cable comes loose or the power fails, start it again with the same choice and it finishes the job.

## Update

Start the tablet normally, connect it, allow USB debugging, and choose **3, Update**. Your apps and data stay.

Coming from One UI 8.5? That is a first install, so back up before you begin.

## If something goes wrong

| You see | Do this |
|---|---|
| **was not changed** | Nothing was written. Read the reason above the message, fix it and start again |
| **NOT FINISHED** | Leave the tablet in FASTBOOT. Try another cable or port, and start the installer again with the same choice |
| **The tablet is not found** | On Windows, install the [Google USB driver](https://developer.android.com/studio/run/win-usb). On Linux, run the installer with `sudo` |
| **"Windows protected your PC"** | The installer is not signed. Choose **More info > Run anyway** |
| **The tablet does not start** | Hold **Volume down + Power** until FASTBOOT appears, and install again |

Still stuck? [Open an issue](../../issues/new/choose) and attach `installer-log.txt`. It does not contain your serial number.

### Going back to HyperOS

Flash Xiaomi's official HyperOS 3 fastboot ROM with its `flash_all` script. This erases the tablet.

> [!CAUTION]
> Never use `flash_all_lock`. It locks the bootloader, and the tablet may then refuse to start.

## How it works

The system comes from Samsung. Xiaomi's own hardware files stay exactly as they are, so the modem, Wi-Fi, display and charging keep the
drivers made for them. A small layer written for this port connects the two.

```mermaid
flowchart TB
    A["<b>One UI 9</b><br/>Galaxy Tab S9 5G system"] --> B["<b>The port</b><br/>calls, sound, camera and security rules"]
    B --> C["<b>Xiaomi's hardware files</b><br/>HyperOS 3, unchanged"]
    C --> D["<b>Monsoon</b><br/>Linux 6.6 kernel"]
```

## Source code and licences

| Part | Licence | Source |
|---|---|---|
| Installer | [MIT](LICENSE) | [`installer/`](installer/) |
| Monsoon kernel | GPL-2.0 | [F-e-n-y-x/monsoon-ruan](https://github.com/F-e-n-y-x/monsoon-ruan) |
| Magisk 31.1 | GPL-3.0 | [topjohnwu/Magisk](https://github.com/topjohnwu/Magisk/tree/v31.1) |

Samsung, Xiaomi, Google and Dolby software remains the property of its owners and is not covered by these licences.

## Thanks

- **noble6** for the `ruan` kernels and device tree that Monsoon is based on
- **[UN1CA](https://github.com/salvogiangri/UN1CA)** and **Nekover2** for what they published about porting One UI
- **The AxionOS maintainers for `ruan`** for the Dolby app, telephony and face unlock groundwork
- `ruan` community who tests and reports

## Disclaimer

An unofficial community project, not connected to Samsung or Xiaomi. Changing the system can void your warranty and is at your own risk.
