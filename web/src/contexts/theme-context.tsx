import { useTheme } from "@heroui/react";
import { createContext, useContext, type ReactNode } from "react";

export type AppThemeMode = "light" | "dark" | "system";

interface ThemeContextValue {
  theme: string | undefined;
  resolvedTheme: string | undefined;
  setTheme: (theme: AppThemeMode) => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

export function ThemeProvider({ children }: { children: ReactNode }) {
  const { theme, resolvedTheme, setTheme } = useTheme("system");

  return (
    <ThemeContext.Provider
      value={{
        theme,
        resolvedTheme,
        setTheme: (next) => setTheme(next),
      }}
    >
      {children}
    </ThemeContext.Provider>
  );
}

export function useAppTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) {
    throw new Error("useAppTheme must be used inside ThemeProvider");
  }
  return ctx;
}
