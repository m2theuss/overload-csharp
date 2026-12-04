import { Routes } from '@angular/router';
import { Home } from './home/home';

export const routes: Routes = [
    { path: 'home', component: Home},
    { path: '**', loadComponent: () => import('./errors/not-found/not-found').then(m=>m.NotFound)}
];
