#version 330

// Shader de exemplo do Gemtty: CRT retro suave (scanlines discretas + leve aberração cromática).

in vec2 fragTexCoord;
in vec4 fragColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform vec2 u_resolution;

out vec4 finalColor;

void main() {
    vec2 uv = fragTexCoord;

    // Aberração cromática sutil nas bordas horizontais
    vec2 offset = vec2(1.5 / u_resolution.x, 0.0);
    float r = texture(texture0, uv + offset).r;
    float g = texture(texture0, uv).g;
    float b = texture(texture0, uv - offset).b;
    float a = texture(texture0, uv).a;

    // Scanlines suaves com base na coordenada Y
    float scanline = sin(uv.y * u_resolution.y * 3.14159) * 0.04;
    vec3 color = vec3(r, g, b) - scanline;

    finalColor = vec4(color, a) * colDiffuse * fragColor;
}
