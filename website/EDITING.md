# Editing the Laser Desk website

The website is three files in this folder:

| File | What's in it |
|---|---|
| `content.js` | **All the words and links.** Headline, features, setup steps, footer, Download link. |
| `style.css` | **Colors and fonts**, in a labeled block at the very top. |
| `index.html` | The page layout and the artwork (eclipse, star, desk, iPad). You rarely need to touch it. |

## See your changes

1. Open this folder on your PC (in GitHub Desktop: Repository > Show in Explorer, then open `website`).
2. Double-click `index.html`. It opens in your browser.
3. Edit `content.js` or `style.css` in Notepad (right-click > Open with > Notepad), save, then press F5 in the browser.

## Change words

In `content.js`, change the text between the quote marks. `**bold**` makes words bold, and `` `backticks` `` show a file path. To add a feature or a setup step, copy one whole line from `{` to `},` and paste it under itself. Keep the commas.

If the page goes blank after an edit, a quote mark or comma is missing on the line you changed.

## Change colors

In `style.css`, change the hex codes in the block at the top. `#000000` is black and `#ffffff` is white. Setting `--grid-size` to `0px` hides the background grid.

## Save it to GitHub

In GitHub Desktop, write a short summary, click **Commit to main**, then **Push origin**.
