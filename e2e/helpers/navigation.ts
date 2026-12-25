import { Page, Response } from '@playwright/test';
import { Sel } from './selectors';

/** Navigate from the books list to a specific book's detail page. */
export async function navigateToBook(page: Page, bookTitle: string): Promise<void> {
  await page.goto('/');
  await page.click(`${Sel.bookCard}:has-text("${bookTitle}") ${Sel.bookLink}`);
  await page.waitForURL(/\/ui\/books\/\d+/);
}

/** Run an action that triggers an HTMX search, and wait for its response. Listens first, so a fast answer isn't missed. */
export async function waitForSearchResponse(page: Page, action: () => Promise<unknown>): Promise<Response> {
  const [response] = await Promise.all([
    page.waitForResponse(resp => resp.url().includes('/ui/books/search')),
    action(),
  ]);
  return response;
}
