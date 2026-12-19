import { mount } from "svelte";
import "@fontsource-variable/vazirmatn";
import "./app.css";
import App from "./App.svelte";

mount(App, { target: document.getElementById("app")! });
