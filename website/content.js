/*
  ============================================================
   LASER DESK WEBSITE: ALL THE WORDS AND LINKS LIVE HERE
  ============================================================
   How to edit:
   - Change any text between the quote marks "like this".
   - Wrap words in **double stars** to make them bold.
   - Wrap words in `backticks` to show them like a file path.
   - To add a feature, setup step or list item, copy one line
     (from { to },) and paste it right under itself.
   - Keep the commas at the ends of lines.
   - Save, then refresh the page to see the change.
   Colors and fonts are at the top of style.css.
  ============================================================
*/

window.SITE = {

  // The page title in the browser tab
  pageTitle: "Laser Desk: the free touch desk for Pangolin BEYOND",

  // Where every Download button goes
  downloadLink: "https://github.com/rickyymendezz/LaserDesk/releases",
  githubLink: "https://github.com/rickyymendezz/LaserDesk",

  // ---------- Top of the page ----------
  hero: {
    badge: "Public beta 0.9 · Version 1.0 on February 2, 2027",
    title: "The touch desk\nfor BEYOND.",
    text: "Laser Desk runs next to Pangolin BEYOND on your show laptop. Color, phaser FX and strobes for every laser, played from the screen or an iPad.",
    downloadButton: "Download for Windows",
    secondButton: "Set up in 5 steps",
    smallLine: "Free · Windows 10 and 11 · Nothing to install"
  },

  // ---------- Features ----------
  featuresTitle: "Everything you reach for in a live set.",
  featuresText: "Laser Desk talks to BEYOND over OSC, so the cues you already built keep working. You play them faster.",
  // The first feature gets the big card with the laser beams
  features: [
    { title: "Color for every laser", text: "Set each laser or a whole row with one tap, matched to BEYOND's color slider. Calibration makes every laser show the same color." },
    { title: "Phaser FX", text: "Ready-made colorways like Fire/Ice, Sunset and Police." },
    { title: "Dimmer FX", text: "Wave, Breathe and Flicker at any BPM, with tap tempo." },
    { title: "Strobes and PANIC", text: "Strobe on the beat, and one button that stops everything." },
    { title: "Direction", text: "Flip all your lasers left or right at once." },
    { title: "Key Binds", text: "Play the desk from your keyboard, flash or toggle." },
    { title: "Layout map", text: "Place your lasers the way they sit on stage." },
    { title: "Zone names from BEYOND", text: "Your lasers are named for you. Needs BEYOND Ultimate." },
    { title: "Bridge status", text: "Lights that show if BEYOND and the desk are connected." },
  ],

  // ---------- Setup ----------
  setupTitle: "Set up in five steps.",
  setupText: "About five minutes, once. After that, every show is: start BEYOND, then open Laser Desk.",
  steps: [
    { title: "Download", text: "Open the newest release and click **LaserDesk-x.x.x-Windows.zip** under Assets." },
    { title: "Unzip", text: "Unzip it to a folder you'll keep, like `Documents\\LaserDesk`. Don't run it from inside the zip." },
    { title: "Turn on OSC in BEYOND", text: "Settings › Configuration › OSC. Enable OSC input on port **12000**." },
    { title: "Start BEYOND, then Laser Desk", text: "Double-click **LaserDesk.exe**. BEYOND shows \"Laser Desk connected\"." },
    { title: "Allow it the first time", text: "If Windows says it protected your PC, click **More info**, then **Run anyway**. If the firewall asks, allow **Private networks**." },
  ],
  needsTitle: "What you need",
  needs: [
    "A Windows 10 or 11 PC",
    "Pangolin BEYOND, Essentials or higher",
    "Optional: an iPad on the same Wi-Fi",
    "Optional: BEYOND Ultimate, for zone names",
  ],

  // ---------- iPad ----------
  ipadTitle: "Walk the room with an iPad.",
  ipadText: "Open the desk in Safari on any iPad on the same Wi-Fi. Big touch buttons, full screen from your Home Screen, no app to install.",
  ipadSteps: [
    "Set the PC's Wi-Fi to Private in Windows.",
    "Open the address the Laser Desk window shows, like `http://192.168.1.42:8765/`.",
    "Tap Share › Add to Home Screen, then Display › iPad.",
  ],

  // ---------- Last section ----------
  finalTitle: "Free. For every show.",
  finalText: "No account, no subscription, no ads.",
  finalButton: "Download Laser Desk",

  // ---------- Bottom of the page ----------
  legal: "Laser Desk is an independent project. It is not made by, affiliated with or endorsed by Pangolin Laser Systems. Pangolin and BEYOND are trademarks of Pangolin Laser Systems, Inc.",
  copyright: "© 2026 Laser Desk",

};
