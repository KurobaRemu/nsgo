### Breaking

- Change `base/richeditor`'s `Plugin.HandleClick` to receive a `Click` instead of separate `pos`, `clicks` and `mod` arguments: replace each `HandleClick: func(v *Session, pos, clicks int, mod bool) bool` with

  ```go
  HandleClick: func(v *Session, c Click) bool {
      if c.Clicks != 1 || !c.Mod || c.Over < 0 {
          return false
      }
      return v.State().Doc.Resolve(c.Over).NodeAfter() != nil
  }
  ```

  `Pos` stays the caret-clamped position, `Over` is the document position of the drawn character or atom under the press (or `-1` outside drawn glyphs), `Clicks` counts consecutive clicks and `Mod` reports whether the platform modifier was held.

### Fixed

- Open a link only when the press lands on a drawn glyph, including the trailing half of its last character and every wrapped line.
