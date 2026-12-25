import { test, expect } from '../helpers/fixtures';
import { SEED } from '../helpers/seed-data';
import { Sel } from '../helpers/selectors';
import { navigateToBook } from '../helpers/navigation';

const { artOfTesting, briefThoughts } = SEED.books;

test.describe('Book Detail', () => {
  // Regression: GetBookByID was returning only 1 highlight per book (assistant-kzo)
  test('shows the author and all highlights of a book', async ({ authedPage }) => {
    await navigateToBook(authedPage, artOfTesting.title);
    await expect(authedPage.locator(Sel.pageTitle)).toContainText(artOfTesting.title);
    await expect(authedPage.locator(Sel.author)).toContainText(artOfTesting.author);

    const highlights = authedPage.locator(Sel.highlight);
    await expect(highlights).toHaveCount(artOfTesting.highlights);

    await expect(authedPage.locator(`text=${artOfTesting.highlights} highlights`)).toBeVisible();
  });

  test('shows single highlight for a book with one highlight', async ({ authedPage }) => {
    await navigateToBook(authedPage, briefThoughts.title);

    const highlights = authedPage.locator(Sel.highlight);
    await expect(highlights).toHaveCount(briefThoughts.highlights);
    await expect(highlights.first()).toContainText(briefThoughts.singleHighlightText);
  });

  test('navigating to non-existent book shows not found', async ({ authedPage }) => {
    await authedPage.goto('/ui/books/99999');
    await expect(authedPage.locator('text=Book not found')).toBeVisible();
  });
});
