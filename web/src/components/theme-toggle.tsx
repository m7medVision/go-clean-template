import { MoonIcon, SunIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "#/components/ui/button";
import { preferredTheme, setTheme, type Theme } from "#/lib/theme";

export function ThemeToggle() {
  const [theme, setThemeState] = useState<Theme>(() => preferredTheme());
  const next = theme === "dark" ? "light" : "dark";

  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-label={next === "dark" ? "Switch to dark theme" : "Switch to light theme"}
      onClick={() => {
        setTheme(next);
        setThemeState(next);
      }}
    >
      {theme === "dark" ? <SunIcon /> : <MoonIcon />}
    </Button>
  );
}
