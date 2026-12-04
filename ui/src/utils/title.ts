let page = "Ella PSAP";
let waiting = 0;

const render = () => {
  document.title = waiting > 0 ? `(${waiting}) ${page}` : page;
};

export function setPageTitle(title: string) {
  page = title;
  render();
}

export function setWaitingCount(count: number) {
  waiting = count;
  render();
}
