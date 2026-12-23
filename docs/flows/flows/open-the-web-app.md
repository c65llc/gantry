---
id: open-the-web-app
title: Recover from a missing page and open the web app
status: shipped
actors: [visitor]
entry: site.not-found
---

---

```starboard-flow
@site.not-found
  #home -> @site.home

@site.home
  #navigation -> @site.app

@site.app
  #example -> @app.ledger
```

---

1. On @site.not-found, select @site.not-found#home to return to @site.home.
2. In @site.home#navigation, choose App to open @site.app.
3. Select @site.app#example to explore a sample without a local project.
