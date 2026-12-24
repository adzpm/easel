import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';

const target = document.getElementById('app')!;
// When a file of the page is gone (parfait was updated while the page was
// open), index.html already says so: a half-styled editor would not help.
if (!target.childElementCount) {
  target.setAttribute('data-started', '1');
  mount(App, { target });
}
