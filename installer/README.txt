One UI 9 for the Redmi Pad Pro 5G and POCO Pad 5G - @VERSION@

ONLY for the 5G models (code name "ruan"). The Wi-Fi models ("dizi") do not work; the installer stops on them.

BEFORE YOU START
1. Unlock the bootloader with Xiaomi's official method. This erases the tablet.
2. The tablet must have HyperOS 3 (OS3.0) or One UI from this project. If it has an older or Chinese system, or you are not sure,
   first install Xiaomi's official HyperOS 3 fastboot ROM with its "flash_all" script.
   NEVER use "flash_all_lock": it locks the bootloader, and the tablet may then refuse to start.
3. Save your files. A first install erases everything on the tablet.
4. Charge the tablet above 50 %. Use a cable that carries data, directly on the computer, without a hub.
5. You need about 15 GB free on the computer.

INSTALL
1. Unpack the whole zip into a normal folder. Do not start the installer from inside the zip.
2. Start the installer:
     Windows  double-click Installer-Windows.exe
              ("Windows protected your PC" can appear, because the program is not signed: More info > Run anyway)
     Linux    ./installer-linux
     Mac      ./installer-mac-apple-chip or ./installer-mac-intel in Terminal
3. Choose 1 (Check only) first. It changes nothing and tells you whether the tablet is ready.
4. Switch the tablet off, then hold Volume down + Power until FASTBOOT appears, and connect it.
5. Choose 2 (Install) and type ERASE when asked.
6. Wait. A bar shows how much is written and about how long it still takes. If it says "busy", the tablet is working: do NOT unplug.
   The installer keeps the computer awake; on a laptop, connect the charger and leave the lid open.
7. The tablet restarts by itself. The first start takes up to 10 minutes. Leave it connected: the installer tells you when Android starts.

UPDATE (keeps apps and data)
Start the tablet normally, connect it, allow USB debugging for the computer, run the installer and choose 3.

THE INSTALLER STOPPED?
"was not changed"   Nothing was written. Read the reason above it, fix it and start again.
"NOT FINISHED"      Leave the tablet in FASTBOOT and start the installer again from the SAME folder with the SAME choice, with another cable or
                    port. It writes everything again, and an update still keeps your data. The same helps after a power cut or if the
                    window was closed. The installer never writes the bootloader, so FASTBOOT keeps working.
"already running"   Another installer window is open. Use that one, or close it first. Never close it while it is writing.
The tablet does     Hold Volume down + Power until FASTBOOT appears and start the installer again with the same choice. If an update still does
not start           not start, use Install (it erases the tablet), and after that "Back to HyperOS" below.
Tablet not found    Windows: install the Google USB driver (developer.android.com/studio/run/win-usb), then in Device Manager open
                    the unknown device "Android" > Update driver > choose from a list > Android Bootloader Interface.
                    Linux: run it with sudo, or install the android-udev-rules package.
Need help           Send the file installer-log.txt from this folder. It does not contain the tablet's serial number.

BACK TO HYPEROS
Flash Xiaomi's official HyperOS 3 fastboot ROM with "flash_all" (not "flash_all_lock"). This erases the tablet.

This is an unofficial project, not connected to Samsung or Xiaomi. Changing the system is at your own risk.
