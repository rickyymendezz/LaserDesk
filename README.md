# Laser Desk

**A free touch desk for Pangolin BEYOND. Color, phaser FX and strobes for live laser shows, on Windows.**

Laser Desk runs next to BEYOND on your show laptop. Play it on the laptop screen, or on an iPad on the same Wi-Fi.

<p align="center">
  <a href="https://github.com/rickyymendezz/LaserDesk/releases">
    <img src="https://img.shields.io/badge/Download-Laser%20Desk%20for%20Windows-ffd200?style=for-the-badge&logo=windows&logoColor=black&labelColor=1b1c20" alt="Download Laser Desk for Windows">
  </a>
  &nbsp;
  <a href="https://rickyymendezz.github.io/laserdesk-site/">
    <img src="https://img.shields.io/badge/Website-laserdesk-ffffff?style=for-the-badge&logo=googlechrome&logoColor=black&labelColor=1b1c20" alt="Laser Desk website">
  </a>
</p>

<p align="center">
  Free &nbsp;·&nbsp; Windows 10 and 11 &nbsp;·&nbsp; Nothing to install
</p>

> **Website:** [rickyymendezz.github.io/laserdesk-site](https://rickyymendezz.github.io/laserdesk-site/)

> **Beta:** Laser Desk 0.9 is the public beta. Version 1.0 is planned for February 2027.

---

## Get started in 5 steps

1. **Download.** Click the yellow button. Open the newest release and click **LaserDesk-x.x.x-Windows.zip** under **Assets**.
2. **Unzip** it to a folder you'll keep, like `Documents\LaserDesk`. Don't run it from inside the zip.
3. **Turn on OSC in BEYOND** (only once): Settings > Configuration > OSC. Enable OSC input on port **12000**.
4. **Start BEYOND**, then double-click **LaserDesk.exe**.
5. **First time only:** if Windows says "Windows protected your PC", click **More info**, then **Run anyway**. If the firewall asks, tick **Private networks** and click **Allow**.

That's it. BEYOND shows **"Laser Desk connected"** and the top of the desk says **BRIDGE LIVE**. Tap a color and your lasers change.

**Every show after that:** start BEYOND, then double-click LaserDesk.exe.

---

## What you need

- A Windows 10 or 11 PC.
- Pangolin BEYOND (Essentials or higher).
- Optional: an iPad on the same Wi-Fi.
- Optional: BEYOND Ultimate, to copy your zone names into Laser Desk.

---

## What it does

- **Color** for every laser or row, matched to BEYOND's color slider
- **Phaser FX** with ready-made colorways like Fire/Ice, Sunset and Police
- **Dimmer FX** like Wave, Breathe and Flicker, at any BPM
- **Strobes**, plus a **PANIC** button that stops everything
- **Direction** buttons that flip all your lasers left or right at once
- **Key Binds** to play the desk from your keyboard
- **Layout map** to place your lasers the way they sit on stage
- **Zone names from BEYOND**, so lasers are named for you
- **Color calibration** so every laser shows the same color
- **Bridge status** lights that show if everything is connected
- **iPad layout** with big touch buttons

---

## Add your lasers

Go to **SETUP > Zones & Rows**. Add one line per laser, left to right on stage, with its BEYOND zone number (zones start at 1, same as BEYOND). Tick which lasers go in each row, then press **SAVE SETUP**.

**Want BEYOND's zone names?** (BEYOND Ultimate) In BEYOND go to Settings > HTTP Server settings, tick **Enable**, port **8088**, **Apply**. Then press **Names from BEYOND** in Laser Desk.

**BEYOND on a different computer?** In Laser Desk go to SETUP > Bridge > BEYOND TARGET, type that computer's IP address, and press **Apply**.

---

## Use an iPad

1. Put the iPad on the same Wi-Fi as the PC, and set that Wi-Fi to **Private** in Windows (Settings > Network & internet > Wi-Fi).
2. The black Laser Desk window shows an address like `http://192.168.1.42:8765/`. Open it in Safari on the iPad.
3. Tap Share > **Add to Home Screen** for a full-screen app.
4. In the desk, tap **Display** > **iPad**.

Use one screen at a time, the PC or the iPad.

---

## Something not working?

- **Top bar says BRIDGE DOWN:** the black Laser Desk window was closed. Start LaserDesk.exe again.
- **Top bar is amber (CHECK BEYOND):** start BEYOND and make sure OSC input is on. Tap the bar for details.
- **Lasers don't change:** check BEYOND's OSC input is on port 12000. SETUP > Bridge > Refresh tests the connection.
- **iPad can't connect:** same Wi-Fi? Wi-Fi set to Private? Laser Desk allowed through Windows Firewall?
- **"Windows protected your PC":** Laser Desk isn't code-signed yet. Click More info > Run anyway. If your browser warns about the download, choose Keep.

More help is in **SETUP INSTRUCTIONS.txt** inside the download. Found a bug? Tell us on the [Issues](https://github.com/rickyymendezz/LaserDesk/issues) page.

---

## Safety

Laser Desk only sends commands to BEYOND. BEYOND's own safety settings and output limits always stay in control.

---

<sub>Laser Desk is an independent project and is not affiliated with, endorsed by or supported by Pangolin Laser Systems. Pangolin and BEYOND are trademarks of their owner.</sub>
