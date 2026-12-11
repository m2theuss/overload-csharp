import { Component, inject, OnInit } from '@angular/core';
import { ConfigHomeService } from './home-service';
import { AuthService } from '../../core/login-service';
import { RouterLink } from '@angular/router';

@Component({
  imports: [RouterLink],
  selector: 'app-home',
  styleUrl: './home.scss',
  templateUrl: './home.html',
})
export class Home{
  private response = inject(ConfigHomeService)
  mensagem = this.response.getDefaultMessage();
}
