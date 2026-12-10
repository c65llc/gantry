---
id: about-and-close
title: Find the version, then close the project
status: shipped
entry: app.project-window
---

The project window shows no version and no brand: the version is in About,
and Close Project goes back to the start screen, which is the only screen
with the app's name.

```mermaid
flowchart TD
  window["@app.project-window"] --> about["@app.about"]
  about --> window
  window --> start["@app.open"]
```

## Steps

1. Open the project menu at @app.project-window#toolbar and choose About Gantry.
2. Read the version in @app.about#version, then choose @app.about#ok.
3. Choose Close Project in the same menu to return to @app.open.
