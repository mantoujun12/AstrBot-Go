export function withAlpha(color: string, alpha: number): string {
  if (!color.startsWith("#")) {
    return color;
  }

  let hex = color.slice(1);
  if (hex.length === 3) {
    hex = hex
      .split("")
      .map((char) => char + char)
      .join("");
  } else if (hex.length === 8) {
    hex = hex.slice(0, 6);
  }

  if (hex.length !== 6) {
    return color;
  }

  const red = Number.parseInt(hex.slice(0, 2), 16);
  const green = Number.parseInt(hex.slice(2, 4), 16);
  const blue = Number.parseInt(hex.slice(4, 6), 16);
  if (Number.isNaN(red) || Number.isNaN(green) || Number.isNaN(blue)) {
    return color;
  }

  return `rgba(${red}, ${green}, ${blue}, ${alpha})`;
}

// In-source tests, stripped from the production bundle by the
// `import.meta.vitest` define in vite.config.ts.
if (import.meta.vitest) {
  const { describe, expect, it } = import.meta.vitest;

  describe("withAlpha", () => {
    it("converts a 6-digit hex color to rgba", () => {
      expect(withAlpha("#ff0000", 0.5)).toBe("rgba(255, 0, 0, 0.5)");
      expect(withAlpha("#1a2b3c", 1)).toBe("rgba(26, 43, 60, 1)");
    });

    it("expands a 3-digit hex color to rgba", () => {
      expect(withAlpha("#f00", 0.8)).toBe("rgba(255, 0, 0, 0.8)");
      expect(withAlpha("#abc", 0.5)).toBe("rgba(170, 187, 204, 0.5)");
    });

    it("strips the alpha channel from an 8-digit hex color", () => {
      expect(withAlpha("#ff0000ff", 0.5)).toBe("rgba(255, 0, 0, 0.5)");
    });

    it("returns the input unchanged for non-hex colors", () => {
      expect(withAlpha("red", 0.5)).toBe("red");
      expect(withAlpha("rgb(255, 0, 0)", 0.5)).toBe("rgb(255, 0, 0)");
    });

    it("returns the input unchanged for hex strings with invalid length", () => {
      expect(withAlpha("#ff00", 0.5)).toBe("#ff00");
      expect(withAlpha("#ff00000", 0.5)).toBe("#ff00000");
    });

    it("returns the input unchanged for invalid hex characters", () => {
      expect(withAlpha("#gggggg", 0.5)).toBe("#gggggg");
    });
  });
}
