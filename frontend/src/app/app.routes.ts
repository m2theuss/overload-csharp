import { Routes } from '@angular/router';
import { Home } from './home/home';

export const routes: Routes = [
    { path: 'home', loadComponent: () => import('./home/home').then(h => h.Home)},
    { path: 'login', loadComponent: () => import('./pages/user/user-login-form/user-login-form').then(f=>f.UserLoginForm)},
    { path: '**', loadComponent: () => import('./errors/not-found/not-found').then(m=>m.NotFound)}
];
