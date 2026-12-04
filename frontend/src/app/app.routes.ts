import { Routes } from '@angular/router';
import { Home } from './home/home';

export const routes: Routes = [
    { path: 'home', loadComponent: () => import('./home/home').then(h => h.Home)},
    { path: 'login', loadComponent: () => import('./pages/user/user-auth-form/user-auth-form').then(f=>f.UserAuthForm)},
    { path: '**', loadComponent: () => import('./errors/not-found/not-found').then(m=>m.NotFound)}
];
