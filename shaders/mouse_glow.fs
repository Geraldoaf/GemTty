#version 330

// Brilho radial sutil acompanhando o ponteiro do mouse (estilo Fluent Reveal).

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform vec2 u_resolution;
uniform vec2 u_mouse; // posição do mouse relativa à área do terminal (origem topo-esquerdo)

out vec4 finalColor;

void main() {
    vec4 base = texture(texture0, fragTexCoord);
    vec2 px = vec2(fragTexCoord.x * u_resolution.x, (1.0 - fragTexCoord.y) * u_resolution.y);

    vec3 color = base.rgb;

    // Só ativa quando o mouse está dentro da área do terminal
    if (u_mouse.x >= 0.0 && u_mouse.x <= u_resolution.x && u_mouse.y >= 0.0 && u_mouse.y <= u_resolution.y) {
        vec3 defaultBG = vec3(18.0, 20.0, 26.0) / 255.0;
        float bgMask = 1.0 - smoothstep(0.03, 0.16, length(base.rgb - defaultBG));

        float dist = length(px - u_mouse);
        float glow = exp(-dist * 0.0085) * 0.14;
        float core = exp(-dist * 0.035) * 0.08;

        // Aplica luz principalmente no fundo e bem de leve no texto
        color += vec3(0.35, 0.62, 1.0) * (glow * mix(0.25, 1.0, bgMask) + core * bgMask);
    }

    finalColor = vec4(color, base.a) * colDiffuse * fragColor;
}
