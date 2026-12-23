import { render } from 'preact';
import { App } from './App';
import { makeTransport } from './api';
import './style.css';

render(<App transport={makeTransport()} />, document.getElementById('app')!);
