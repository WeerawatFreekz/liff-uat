import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/anuphan';
import './styles.css';
import { App } from './App';
import { AccountApp } from './Account';

// One code base, two websites: the back office, and the owner's account
// (VITE_ACCOUNT=1, or `npm run dev:account`).
const Root = import.meta.env.VITE_ACCOUNT || import.meta.env.MODE === 'account' ? AccountApp : App;

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);
