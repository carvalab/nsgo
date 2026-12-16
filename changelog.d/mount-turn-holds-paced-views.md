### Fixed

- Leave the views out of sight for the next display frame's turn when an event, a timer or a message from the main thread changes the screen, as NSH's `hold_paced_mounts` does, so a scroll view's overscan no longer adds its views to the commit that answers the input.
