import { describe, expect, it } from "vitest";
import { formatCompact } from "./format";

// getLocale() defaults to the base locale (en) under vitest (no cookie).
describe("formatCompact", () => {
	it("leaves small numbers intact", () => {
		expect(formatCompact(0)).toBe("0");
		expect(formatCompact(20)).toBe("20");
		expect(formatCompact(999)).toBe("999");
	});
	it("abbreviates thousands and millions", () => {
		expect(formatCompact(4123)).toBe("4.1K");
		expect(formatCompact(177)).toBe("177");
		expect(formatCompact(1_200_000)).toBe("1.2M");
	});
});
