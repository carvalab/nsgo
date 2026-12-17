### Fixed

- Read the user's own short date format on Apple platforms from `AppleICUDateFormatStrings`, as NSH does (#4819 by @carvalab).
- Convert Windows `LOCALE_SSHORTDATE` date pictures to ICU patterns with quoted literals, escaped quotes and quoted non-field letters, as NSH does (#4819 by @carvalab).
- Refuse an empty, over-63-byte or control-character short date pattern on Apple, Windows, Android and Linux so the CLDR pattern applies (#4819 by @carvalab).
