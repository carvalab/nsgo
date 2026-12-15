### Fixed

- Build the rows of an `Each` in a culling scroll view only near the viewport, as NSH does: each row not built yet is one placeholder node with no native view, sized by the rows built beside it, built in place when it comes near, so a key that clears and restores a long list builds only the rows in sight and the overscan (#4683 by @carvalab).
