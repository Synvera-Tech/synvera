import { expect, test } from "@playwright/test";

// Manual de Coluna 3ª ed. 2025, p.9: 3.07.15.02-4 is billed per segment, while 3.07.32.02-6
// (bone graft) is billed only once per surgery.
const PER_SEGMENT = "3.07.15.02-4";
const ONCE_PER_SURGERY = "3.07.32.02-6";

test("each code has its own quantity, editable only when the manual multiplies it", async ({ page }) => {
  await page.goto("/procedure?q=Artrodese%20cervical%20anterior");
  await page.getByText("ARTRODESE CERVICAL ANTERIOR", { exact: false }).first().click();

  const quantity = page.getByLabel(`Quantidade de ${PER_SEGMENT}`);
  await expect(quantity).toHaveValue("1");
  await expect(page.getByTestId(`fixed-qty-${ONCE_PER_SURGERY}`)).toBeVisible();
  await expect(page.getByLabel(`Quantidade de ${ONCE_PER_SURGERY}`)).toHaveCount(0);
  await expect(page.getByText("Quantidade do procedimento principal")).toHaveCount(0);

  const recalculated = page.waitForResponse(
    (r) =>
      r.url().includes("/api/calculate") &&
      (r.request().postDataJSON().selected_codes as { cbhpm_code: string; quantity_selected: number }[]).some(
        (c) => c.cbhpm_code === PER_SEGMENT && c.quantity_selected === 3,
      ),
  );
  await quantity.fill("3");
  const body = JSON.stringify(await (await recalculated).json());
  expect(body).toMatch(/"quantity_multiplier":3\b/);
});
