// A question before something that cannot be taken back, in the app's own
// window: if (await ask({ title, text, accept, danger })) …
export const question = $state({ open: null });

export function ask(q) {
  question.open?.done(false);
  return new Promise((resolve) => {
    question.open = {
      ...q,
      done(yes) {
        question.open = null;
        resolve(yes);
      },
    };
  });
}
