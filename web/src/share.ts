import { mount } from 'svelte';
import 'leaflet/dist/leaflet.css';
import './style.css';
import SharePage from './SharePage.svelte';
import { applyTheme, getInitialTheme } from './model';

applyTheme(getInitialTheme());
mount(SharePage, { target: document.getElementById('app')! });
